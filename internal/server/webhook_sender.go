package server

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type webhookSender struct {
	key    []byte
	client *http.Client
}

func (s *Server) SetWebhookKey(secret string) error {
	if secret == "" {
		return nil
	}
	if !digestPattern.MatchString(secret) {
		return errors.New("REALM_WEBHOOK_KEY must contain 64 lowercase hexadecimal characters")
	}
	key, _ := hex.DecodeString(secret)
	s.hooks = &webhookSender{key, &http.Client{
		Timeout: 8 * time.Second,
		Transport: &http.Transport{DialContext: webhookDial, TLSHandshakeTimeout: 4 * time.Second,
			MaxIdleConns: 16, IdleConnTimeout: 30 * time.Second},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
	s.Config.Webhooks = true
	return nil
}

func callbackURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Fragment != "" ||
		(u.Port() != "" && u.Port() != "443") || len(raw) > 500 || strings.Contains(u.Hostname(), "%") {
		return nil, errors.New("provide a public HTTPS callback URL")
	}
	if ip, err := netip.ParseAddr(u.Hostname()); err == nil {
		if !publicCallbackIP(ip) {
			return nil, errors.New("callback address must be publicly routable")
		}
	} else if !strings.Contains(strings.TrimSuffix(u.Hostname(), "."), ".") {
		return nil, errors.New("callback must use a public hostname")
	}
	return u, nil
}

var callbackExcluded = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"), netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("2001::/23"), netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"),
}
var publicIPv6 = netip.MustParsePrefix("2000::/3")

func publicCallbackIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Is6() && !publicIPv6.Contains(ip) {
		return false
	}
	for _, prefix := range callbackExcluded {
		if prefix.Contains(ip) {
			return false
		}
	}
	return true
}

func webhookDial(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return nil, err
	}
	dialer := &net.Dialer{Timeout: 3 * time.Second}
	for _, ip := range ips {
		if !publicCallbackIP(ip) {
			continue
		}
		conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		if err == nil {
			return conn, nil
		}
	}
	return nil, errors.New("callback has no reachable public address")
}

func webhookMAC(key []byte, data ...[]byte) []byte {
	mac := hmac.New(sha256.New, key)
	for _, part := range data {
		mac.Write(part)
	}
	return mac.Sum(nil)
}

func (s *webhookSender) signingKey(anchor, id string) []byte {
	return webhookMAC(s.key, []byte("realm-webhook/v1\n"+anchor+"\n"+id))
}

func (s *webhookSender) send(ctx context.Context, job hookDelivery) int {
	u, err := callbackURL(job.url)
	if err != nil {
		return 0
	}
	id := strconv.FormatInt(job.id, 10)
	timestamp := strconv.FormatInt(time.Now().Unix(), 10)
	op := []byte(timestamp + "." + id + ".")
	signature := hex.EncodeToString(webhookMAC(s.signingKey(job.anchor, job.hook), op, job.body))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), bytes.NewReader(job.body))
	if err != nil {
		return 0
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Realm Webhooks")
	req.Header.Set("X-Realm-Delivery", id)
	req.Header.Set("X-Realm-Timestamp", timestamp)
	req.Header.Set("X-Realm-Signature", "sha256="+signature)
	res, err := s.client.Do(req)
	if err != nil {
		return 0
	}
	defer res.Body.Close()
	return res.StatusCode
}
