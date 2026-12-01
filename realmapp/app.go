// Package realmapp loads the same service configuration for both Realm runtimes.
package realmapp

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"time"

	rpc "github.com/gnolang/gno/tm2/pkg/bft/rpc/client"
	"github.com/greyw0rks/realm/internal/gnochain"
	"github.com/greyw0rks/realm/internal/server"
)

func env(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

func Open(ctx context.Context) (*server.Server, func(), error) {
	namespace := env("REALM_NAMESPACE", "realm")
	prefix := "gno.land/r/" + namespace
	cfg := server.Config{
		Namespace: namespace,
		ChainID:   env("REALM_CHAIN_ID", "dev"), Network: env("REALM_NETWORK", "Local Gno"),
		RPC: env("REALM_RPC", "http://127.0.0.1:26657"), Web: env("REALM_GNOWEB", "http://127.0.0.1:8888"),
		Project:    env("REALM_PROJECT_PATH", prefix+"/project/v1"),
		Verify:     env("REALM_VERIFY_PATH", prefix+"/verify/v1"),
		Bounties:   env("REALM_BOUNTIES_PATH", prefix+"/bounties/v1"),
		Governance: env("REALM_GOVERNANCE_PATH", prefix+"/governance/v1"),
		Treasury:   env("REALM_TREASURY_PATH", prefix+"/treasury/v1"),
	}
	if !gnochain.ValidPath("gno.land/p/"+namespace+"/access/v1") ||
		!gnochain.ValidPath(cfg.Project) || !gnochain.ValidPath(cfg.Verify) || !gnochain.ValidPath(cfg.Bounties) ||
		!gnochain.ValidPath(cfg.Governance) || !gnochain.ValidPath(cfg.Treasury) {
		return nil, nil, errors.New("invalid configured realm paths")
	}
	origin := env("REALM_PUBLIC_ORIGIN", "http://localhost:3049")
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, nil, errors.New("REALM_PUBLIC_ORIGIN must be an HTTP(S) origin without a path")
	}
	anchorHeight, err := strconv.ParseInt(env("REALM_ANCHOR_HEIGHT", "1"), 10, 64)
	if err != nil || anchorHeight < 1 {
		return nil, nil, errors.New("REALM_ANCHOR_HEIGHT must be a positive block height")
	}
	anchor := os.Getenv("REALM_ANCHOR_HASH")
	if cfg.ChainID != "dev" && anchor == "" {
		return nil, nil, errors.New("set REALM_ANCHOR_HASH to a trusted block hash when using a shared network")
	}
	node, err := rpc.NewHTTPClient(cfg.RPC, rpc.WithRequestTimeout(4*time.Second))
	if err != nil {
		return nil, nil, err
	}
	store, err := server.OpenStore(ctx, env("REALM_DATABASE_URL", os.Getenv("DATABASE_URL")))
	if err != nil {
		return nil, nil, err
	}
	publicSource := &http.Client{Timeout: 6 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	chain := gnochain.Chain{RPC: node, ID: cfg.ChainID, AnchorHeight: anchorHeight, ExpectedAnchor: anchor}
	assistant, err := server.NewAssistant(env("REALM_OLLAMA_URL", "http://127.0.0.1:11434"), os.Getenv("REALM_OLLAMA_MODEL"))
	if err != nil {
		store.Close()
		return nil, nil, err
	}
	cfg.Assistant = assistant != nil
	app := server.New(chain, cfg, store, origin, publicSource)
	app.Assistant = assistant
	if err := app.SetWebhookKey(os.Getenv("REALM_WEBHOOK_KEY")); err != nil {
		store.Close()
		return nil, nil, err
	}
	if err := app.SetGitHubApp(os.Getenv("REALM_GITHUB_APP_ID"), os.Getenv("REALM_GITHUB_APP_SLUG"),
		os.Getenv("REALM_GITHUB_PRIVATE_KEY"), os.Getenv("REALM_GITHUB_WEBHOOK_SECRET")); err != nil {
		store.Close()
		return nil, nil, err
	}
	if err := app.SetWorkerToken(os.Getenv("REALM_WORKER_TOKEN")); err != nil {
		store.Close()
		return nil, nil, err
	}
	return app, store.Close, nil
}
