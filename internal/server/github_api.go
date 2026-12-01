package server

import (
	"bytes"
	"context"
	"crypto"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type githubApp struct {
	id     string
	key    *rsa.PrivateKey
	secret []byte
	client *http.Client
}

func (s *Server) SetGitHubApp(id, slug, key, secret string) error {
	if id == "" && slug == "" && key == "" && secret == "" {
		return nil
	}
	appID, err := strconv.ParseInt(id, 10, 64)
	block, _ := pem.Decode([]byte(strings.ReplaceAll(key, "\\n", "\n")))
	if err != nil || appID < 1 || !idPattern.MatchString(slug) || block == nil || len(secret) < 16 {
		return errors.New("GitHub App requires an ID, slug, RSA private key, and webhook secret")
	}
	private, err := x509.ParsePKCS1PrivateKey(block.Bytes)
	if err != nil {
		parsed, _ := x509.ParsePKCS8PrivateKey(block.Bytes)
		private, _ = parsed.(*rsa.PrivateKey)
	}
	if private == nil || private.N.BitLen() < 2048 || private.Validate() != nil {
		return errors.New("GitHub App requires a valid RSA private key")
	}
	s.github = &githubApp{id, private, []byte(secret), &http.Client{
		Timeout:       6 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
	s.Config.GitHubApp = slug
	return nil
}

func (g *githubApp) signed(body []byte, signature string) bool {
	if !strings.HasPrefix(signature, "sha256=") {
		return false
	}
	digest, err := hex.DecodeString(strings.TrimPrefix(signature, "sha256="))
	return err == nil && hmac.Equal(digest, webhookMAC(g.secret, body))
}

func (g *githubApp) jwt(now time.Time) (string, error) {
	claims, _ := json.Marshal(map[string]any{"iss": g.id, "iat": now.Add(-30 * time.Second).Unix(), "exp": now.Add(8 * time.Minute).Unix()})
	msg := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"RS256","typ":"JWT"}`)) + "." + base64.RawURLEncoding.EncodeToString(claims)
	digest := sha256.Sum256([]byte(msg))
	sig, err := rsa.SignPKCS1v15(rand.Reader, g.key, crypto.SHA256, digest[:])
	if err != nil {
		return "", err
	}
	return msg + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}

func (g *githubApp) call(ctx context.Context, method, path, token string, data, out any) error {
	var body io.Reader
	if data != nil {
		raw, err := json.Marshal(data)
		if err != nil {
			return err
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, "https://api.github.com"+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Realm Guard")
	res, err := g.client.Do(req)
	if err != nil {
		return errors.New("GitHub request failed")
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return fmt.Errorf("GitHub returned HTTP %d", res.StatusCode)
	}
	if out != nil {
		return json.NewDecoder(io.LimitReader(res.Body, 2<<20)).Decode(out)
	}
	return nil
}

func (g *githubApp) installationToken(ctx context.Context, install, repositoryID int64, repository string) (string, error) {
	jwt, err := g.jwt(time.Now())
	if err != nil {
		return "", err
	}
	var response struct{ Token string }
	input := map[string]any{}
	if repositoryID > 0 {
		input["repository_ids"] = []int64{repositoryID}
	} else {
		_, name, _ := strings.Cut(repository, "/")
		input["repositories"] = []string{name}
	}
	err = g.call(ctx, http.MethodPost, fmt.Sprintf("/app/installations/%d/access_tokens", install), jwt, input, &response)
	if err == nil && response.Token == "" {
		err = errors.New("GitHub did not issue an installation token")
	}
	return response.Token, err
}
