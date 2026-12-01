// Package realm provides a client for Realm's public Gno project and escrow API.
package realm

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/greyw0rks/realm/kit"
)

type Client struct {
	origin    *url.URL
	transport *http.Client
}

func New(origin string, client *http.Client) (*Client, error) {
	parsed, err := url.Parse(origin)
	if err != nil || parsed.Host == "" || parsed.User != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") ||
		parsed.RawQuery != "" || parsed.Fragment != "" || (parsed.Path != "" && parsed.Path != "/") {
		return nil, fmt.Errorf("invalid Realm HTTP(S) origin")
	}
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	return &Client{origin: parsed, transport: client}, nil
}

type Project struct {
	ID, Name, Owner string
	Created         int64
}

type Bounty struct {
	ID, Project, Title, Terms, Funder, Arbiter string
	Amount, Locked, Paid, Refunded             int64
	Deadline                                   int64
	Milestones                                 []string
}

type Receipt struct {
	Project, Report, Source, Target, Publisher string
	Created                                    int64
	Revoked                                    bool
}

type KitCatalog struct {
	Namespace string
	Modules   []kit.Module
}

type KitSource struct {
	Path, Source, SourceHash string
	Height                   int64
}

type Vault struct {
	Available                       int64 `json:"available,string"`
	Remaining, Limit, Period, Delay int64
	Required                        int
	Reviewers                       []string
}

type Payment struct {
	ID, Creator, Recipient, Digest, Status string
	Amount, Deadline, Opens                int64
	Approvals                              []string
}

type TreasuryOverview struct {
	Vault    *Vault
	Payments []Payment
}

func (c *Client) Projects(ctx context.Context, offset int) ([]Project, error) {
	var records []Project
	err := c.get(ctx, "/api/projects", offset, &records)
	return records, err
}

func (c *Client) Bounties(ctx context.Context, offset int) ([]Bounty, error) {
	var records []Bounty
	err := c.get(ctx, "/api/bounties", offset, &records)
	return records, err
}

func (c *Client) Receipt(ctx context.Context, project, hash string) (Receipt, error) {
	var record Receipt
	if !validID(project) || len(hash) != 64 || !validHex(hash) {
		return record, fmt.Errorf("invalid project id or report digest")
	}
	err := c.get(ctx, "/api/projects/"+project+"/receipts/"+hash, 0, &record)
	return record, err
}

func (c *Client) Kit(ctx context.Context) (KitCatalog, error) {
	var catalog KitCatalog
	err := c.get(ctx, "/api/kit", 0, &catalog)
	return catalog, err
}

func (c *Client) KitSource(ctx context.Context, id string) (KitSource, error) {
	var source KitSource
	if !validID(id) {
		return source, fmt.Errorf("invalid Kit module id")
	}
	err := c.get(ctx, "/api/kit/"+id, 0, &source)
	return source, err
}

func (c *Client) Treasury(ctx context.Context, project string, offset int) (TreasuryOverview, error) {
	var overview TreasuryOverview
	if !validID(project) {
		return overview, fmt.Errorf("invalid project id")
	}
	err := c.get(ctx, "/api/projects/"+project+"/treasury", offset, &overview)
	return overview, err
}

func validHex(value string) bool {
	for _, r := range value {
		if !(r >= 'a' && r <= 'f' || r >= '0' && r <= '9') {
			return false
		}
	}
	return true
}

func validID(value string) bool {
	if len(value) == 0 || len(value) > 48 {
		return false
	}
	for i, r := range value {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' && i > 0 && i < len(value)-1) {
			return false
		}
	}
	return true
}

func (c *Client) get(ctx context.Context, path string, offset int, dst any) error {
	endpoint := *c.origin
	endpoint.Path = path
	if offset != 0 {
		endpoint.RawQuery = "offset=" + strconv.Itoa(offset)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return err
	}
	resp, err := c.transport.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		var failure struct{ Error string }
		_ = json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&failure)
		return fmt.Errorf("Realm API returned HTTP %d %s", resp.StatusCode, failure.Error)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(dst)
}
