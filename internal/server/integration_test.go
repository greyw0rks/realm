package server

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gnolang/gno/gno.land/pkg/gnoclient"
	"github.com/gnolang/gno/gno.land/pkg/sdk/vm"
	rpc "github.com/gnolang/gno/tm2/pkg/bft/rpc/client"
	"github.com/gnolang/gno/tm2/pkg/crypto"
	"github.com/gnolang/gno/tm2/pkg/crypto/keys"
	"github.com/gnolang/gno/tm2/pkg/crypto/secp256k1"
	"github.com/gnolang/gno/tm2/pkg/std"
	"github.com/greyw0rks/realm/internal/gnochain"
	"github.com/greyw0rks/realm/internal/guard"
)

func localKey(role string) secp256k1.PrivKeySecp256k1 {
	return secp256k1.GenPrivKeySecp256k1([]byte("Public local Realm smoke test fixture: " + role))
}

func TestLocalWalletAddresses(t *testing.T) {
	if os.Getenv("REALM_EMIT_SMOKE_ACCOUNTS") != "1" {
		t.Skip("development fixture helper")
	}
	for _, role := range []string{"owner", "contributor", "arbitrator"} {
		t.Log("FIXTURE", localKey(role).PubKey().Address())
	}
}

func localEndpoint(t *testing.T, raw string) string {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "http" || u.User != nil || net.ParseIP(u.Hostname()) == nil || !net.ParseIP(u.Hostname()).IsLoopback() {
		t.Fatalf("use explicit loopback HTTP endpoints for local smoke tests: %s", raw)
	}
	return strings.TrimRight(raw, "/")
}

type smokeWallet struct {
	key     secp256k1.PrivKeySecp256k1
	address crypto.Address
	chain   gnoclient.Client
}

func walletOn(t *testing.T, node *rpc.RPCClient, role string) smokeWallet {
	t.Helper()
	key := localKey(role)
	kb := keys.NewInMemory()
	if err := kb.ImportPrivKey(role, key, ""); err != nil {
		t.Fatal(err)
	}
	return smokeWallet{
		key: key, address: key.PubKey().Address(),
		chain: gnoclient.Client{RPCClient: node, Signer: gnoclient.SignerFromKeybase{Keybase: kb, Account: role, ChainID: "dev"}},
	}
}

func (s smokeWallet) call(t *testing.T, ok bool, path, method, send string, args ...string) {
	t.Helper()
	coins, err := std.ParseCoins(send)
	if err != nil {
		t.Fatal(err)
	}
	result, err := s.chain.Call(gnoclient.BaseTxCfg{GasFee: "30000ugnot", GasWanted: 20_000_000}, vm.MsgCall{
		Caller: s.address, PkgPath: path, Func: method, Args: args, Send: coins,
	})
	if result != nil && err == nil && (result.CheckTx.Error != nil || result.DeliverTx.Error != nil) {
		err = fmt.Errorf("check: %v; deliver: %v (%s)", result.CheckTx.Error, result.DeliverTx.Error, result.DeliverTx.Log)
	}
	if (err == nil) != ok {
		t.Fatalf("%s %s: expected success=%v, got %v", path, method, ok, err)
	}
}

func (s smokeWallet) balance(t *testing.T) int64 {
	t.Helper()
	coins, _, err := s.chain.QueryBalance(s.address)
	if err != nil {
		t.Fatal(err)
	}
	return coins.AmountOf("ugnot")
}

type smokeAPI struct {
	base   string
	client *http.Client
}

func (a smokeAPI) request(t *testing.T, method, endpoint string, body any, code int) []byte {
	t.Helper()
	var data []byte
	if body != nil {
		data, _ = json.Marshal(body)
	}
	req, err := http.NewRequest(method, a.base+"/api/"+endpoint, bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := a.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil || resp.StatusCode != code {
		t.Fatalf("%s %s: expected %d, returned %d: %s", method, endpoint, code, resp.StatusCode, raw)
	}
	return raw
}

func decodeSmoke[T any](t *testing.T, data []byte) T {
	t.Helper()
	var value T
	if err := json.Unmarshal(data, &value); err != nil {
		t.Fatal(err)
	}
	return value
}

func signInSmoke(t *testing.T, api smokeAPI, w smokeWallet) {
	t.Helper()
	challenge := decodeSmoke[struct{ Nonce, Message string }](t, api.request(t, "POST", "auth/challenge", map[string]string{"address": w.address.String()}, 200))
	proof, err := w.key.Sign(signBytes("dev", w.address.String(), challenge.Message))
	if err != nil {
		t.Fatal(err)
	}
	pub := w.key.PubKey().(secp256k1.PubKeySecp256k1)
	signature := map[string]string{"nonce": challenge.Nonce, "publicKey": base64.StdEncoding.EncodeToString(pub[:]), "signature": base64.StdEncoding.EncodeToString(proof)}
	api.request(t, "POST", "auth/session", signature, 200)
	api.request(t, "POST", "auth/session", signature, 401)
}

func TestLocalRealmWorkflow(t *testing.T) {
	if os.Getenv("REALM_SMOKE_RPC") == "" {
		t.Skip("set REALM_SMOKE_RPC and REALM_SMOKE_API for the disposable local Gno network")
	}
	localRPC := localEndpoint(t, os.Getenv("REALM_SMOKE_RPC"))
	localAPI := localEndpoint(t, os.Getenv("REALM_SMOKE_API"))
	node, err := rpc.NewHTTPClient(localRPC, rpc.WithRequestTimeout(12*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	chain := gnochain.Chain{RPC: node, ID: "dev", AnchorHeight: 1}
	if _, err = chain.Snapshot(ctx); err != nil {
		t.Fatal(err)
	}
	makeAPI := func() smokeAPI {
		jar, _ := cookiejar.New(nil)
		return smokeAPI{base: localAPI, client: &http.Client{Jar: jar, Timeout: 20 * time.Second}}
	}
	api := makeAPI()
	api.request(t, "GET", "health", nil, 200)
	config := decodeSmoke[Config](t, api.request(t, "GET", "config", nil, 200))
	if config.ChainID != "dev" || config.RPC != localRPC {
		t.Fatalf("smoke API must use the disposable local RPC")
	}
	module := decodeSmoke[struct {
		Path       string
		SourceHash string
		Height     int64
	}](t, api.request(t, "GET", "kit/delegation", nil, 200))
	if module.Path != "gno.land/p/"+config.Namespace+"/delegation/v1" || len(module.SourceHash) != 64 || module.Height < 1 {
		t.Fatalf("unexpected deployed Kit metadata: %+v", module)
	}
	owner := walletOn(t, node, "owner")
	contributor := walletOn(t, node, "contributor")
	arbiter := walletOn(t, node, "arbitrator")
	signInSmoke(t, api, owner)
	project := "realm-smoke-" + strconv.FormatInt(time.Now().UnixNano(), 36)
	owner.call(t, true, config.Project, "Register", "", project, "Realm Verification Example")
	access := decodeSmoke[struct{ Role string }](t, api.request(t, "GET", "projects/"+project+"/access?address="+owner.address.String(), nil, 200))
	if access.Role != "owner" {
		t.Fatalf("unexpected project role: %s", access.Role)
	}

	scan := decodeSmoke[struct {
		Hash   string
		Report guard.Report
	}](t,
		api.request(t, "POST", "guard/scan", guard.Input{Target: config.Project, Compare: true}, 200))
	if scan.Report.Deployment == nil || !scan.Report.Deployment.Matches || scan.Report.Deployment.Dependencies["gno.land/p/"+config.Namespace+"/access/v1"] == "" {
		t.Fatal("expected exact deployed source and dependency match")
	}
	payload := api.request(t, "GET", "artifacts/report/"+scan.Hash, nil, 200)
	if guard.Digest(payload) != scan.Hash {
		t.Fatal("report digest mismatch")
	}
	contributor.call(t, false, config.Verify, "Publish", "", project, scan.Hash, scan.Report.SourceHash, scan.Report.Target)
	owner.call(t, true, config.Verify, "Publish", "", project, scan.Hash, scan.Report.SourceHash, scan.Report.Target)
	api.request(t, "GET", "projects/"+project+"/receipts/"+scan.Hash, nil, 200)
	api.request(t, "POST", "projects/"+project+"/monitors", map[string]string{"hash": scan.Hash}, 200)
	t.Log("verified project, deployment fingerprint, receipt, and monitoring baseline")

	terms := decodeSmoke[struct{ Hash string }](t, api.request(t, "POST", "artifacts/terms", map[string]string{
		"description": "Add permission tests", "acceptance": "Reproducible passing authorization tests", "repository": "",
	}, 200))
	deadline := strconv.FormatInt(time.Now().Add(time.Hour).Unix(), 10)
	bounty := project + "-work"
	owner.call(t, true, config.Bounties, "Fund", "2000000ugnot", project, bounty, "Add permission tests", terms.Hash, deadline, "2", arbiter.address.String())
	contributorAPI := makeAPI()
	signInSmoke(t, contributorAPI, contributor)
	org := "organizations/" + project
	api.request(t, "POST", "organizations", map[string]string{"id": project, "name": "Smoke team"}, 200)
	contributorAPI.request(t, "GET", org, nil, 404)
	api.request(t, "POST", org+"/projects/"+project, map[string]bool{"attached": true}, 200)
	invite := decodeSmoke[struct{ Token string }](t, api.request(t, "POST", org+"/invites",
		map[string]string{"wallet": contributor.address.String(), "role": "member"}, 200))
	api.request(t, "POST", "organizations/accept", map[string]string{"token": invite.Token}, 404)
	contributorAPI.request(t, "POST", "organizations/accept", map[string]string{"token": invite.Token}, 200)
	contributorAPI.request(t, "POST", "organizations/accept", map[string]string{"token": invite.Token}, 404)
	contributorAPI.request(t, "POST", org+"/invites", map[string]string{"wallet": arbiter.address.String(), "role": "member"}, 403)
	api.request(t, "POST", org+"/members/"+contributor.address.String(), map[string]string{"role": "admin"}, 200)
	contributorAPI.request(t, "POST", org+"/invites", map[string]string{"wallet": arbiter.address.String(), "role": "admin"}, 403)
	teams := decodeSmoke[[]struct{ ID, Role string }](t, contributorAPI.request(t, "GET", "organizations", nil, 200))
	found := false
	for _, team := range teams {
		found = found || team.Role == "admin" && team.ID == project
	}
	if !found {
		t.Fatalf("unexpected organization listing: %+v", teams)
	}
	settings := decodeSmoke[struct {
		Projects []string
		Audit    []json.RawMessage
	}](t, api.request(t, "GET", org, nil, 200))
	if len(settings.Projects) != 1 || settings.Projects[0] != project || len(settings.Audit) < 5 {
		t.Fatalf("unexpected organization project or audit record: %+v", settings)
	}
	t.Log("verified organization invites, replay prevention, roles, project linkage, and audit")

	hookPath := "projects/" + project + "/webhooks"
	var hook struct{ ID, SigningKey string }
	if config.Webhooks {
		contributorAPI.request(t, "POST", hookPath, map[string]string{"url": "https://receiver.realm.invalid/events"}, 403)
		api.request(t, "POST", hookPath, map[string]string{"url": "https://127.0.0.1/api"}, 400)
		hook = decodeSmoke[struct{ ID, SigningKey string }](t, api.request(t, "POST", hookPath,
			map[string]string{"url": "https://receiver.realm.invalid/events"}, 200))
		hooks := api.request(t, "GET", hookPath, nil, 200)
		if len(hook.ID) != 64 || len(hook.SigningKey) != 64 || bytes.Contains(hooks, []byte(hook.SigningKey)) {
			t.Fatal("webhook key must be returned once")
		}
	}
	privateScan := decodeSmoke[struct{ Hash, Visibility string }](t, api.request(t, "POST", "guard/scan", map[string]any{
		"target": "gno.land/p/" + config.Namespace + "/private_example/v1", "visibility": "private",
		"files": map[string]string{"private_example.gno": "package private_example\n\n// " + project + "\nfunc Version() int { return 1 }\n"},
	}, 200))
	if privateScan.Visibility != "private" {
		t.Fatalf("expected a private scan, got %+v", privateScan)
	}
	privatePath := "guard/reports/" + privateScan.Hash
	makeAPI().request(t, "GET", privatePath+"/artifact", nil, 401)
	contributorAPI.request(t, "GET", privatePath+"/artifact", nil, 404)
	contributorAPI.request(t, "POST", privatePath+"/publish", map[string]bool{"confirm": true}, 404)
	publicPath := "artifacts/report/" + privateScan.Hash
	api.request(t, "GET", publicPath, nil, 404)
	owned := api.request(t, "GET", privatePath+"/artifact", nil, 200)
	if guard.Digest(owned) != privateScan.Hash {
		t.Fatal("private report digest mismatch")
	}
	api.request(t, "POST", privatePath+"/publish", map[string]bool{"confirm": false}, 400)
	api.request(t, "POST", privatePath+"/publish", map[string]bool{"confirm": true}, 200)
	if public := makeAPI().request(t, "GET", publicPath, nil, 200); !bytes.Equal(public, owned) {
		t.Fatal("published report differs from the saved report")
	}
	t.Log("verified private Guard isolation and byte-preserving publication")

	evidence := decodeSmoke[struct{ Hash string }](t, contributorAPI.request(t, "POST", "artifacts/evidence", map[string]string{
		"reference": "Local smoke test submission", "notes": "Tests and reproducible evidence",
	}, 200))
	contributor.call(t, true, config.Bounties, "Submit", "", bounty, "1", evidence.Hash)
	contributor.call(t, true, config.Bounties, "Submit", "", bounty, "2", evidence.Hash)
	contributor.call(t, false, config.Bounties, "Approve", "", bounty, "1", contributor.address.String())
	before := contributor.balance(t)
	owner.call(t, true, config.Bounties, "Approve", "", bounty, "1", contributor.address.String())
	owner.call(t, false, config.Bounties, "Approve", "", bounty, "1", contributor.address.String())
	if delta := contributor.balance(t) - before; delta != 1_000_000 {
		t.Fatalf("expected one 1 GNOT payout, got %d ugnot", delta)
	}
	contributor.call(t, true, config.Bounties, "OpenDispute", "", bounty, "2", contributor.address.String(), evidence.Hash)
	owner.call(t, false, config.Bounties, "Approve", "", bounty, "2", contributor.address.String())
	before = contributor.balance(t)
	arbiter.call(t, true, config.Bounties, "Resolve", "", bounty, "2", "400000", evidence.Hash)
	if delta := contributor.balance(t) - before; delta != 400_000 {
		t.Fatalf("expected a partial 0.4 GNOT payout, got %d ugnot", delta)
	}
	ledger := decodeSmoke[struct{ Amount, Locked, Paid, Refunded int64 }](t, api.request(t, "GET", "bounties/"+bounty, nil, 200))
	if ledger.Amount != 2_000_000 || ledger.Locked != 0 || ledger.Paid != 1_400_000 || ledger.Refunded != 600_000 {
		t.Fatalf("invalid settlement ledger: %+v", ledger)
	}
	t.Log("verified native GNOT balances, authorization, duplicate rejection, partial dispute payout, and refund")

	owner.call(t, true, config.Governance, "SetVoter", "", project, contributor.address.String(), "true")
	owner.call(t, true, config.Governance, "Propose", "", project, "vote", "Accept policy", "Accept the published contribution policy.", deadline, "5000", "6700")
	owner.call(t, true, config.Governance, "SetVoter", "", project, contributor.address.String(), "false")
	contributor.call(t, true, config.Governance, "Vote", "", project, "vote", "yes")
	contributor.call(t, false, config.Governance, "Vote", "", project, "vote", "yes")
	api.request(t, "GET", "projects/"+project+"/voters", nil, 200)
	proposals := decodeSmoke[[]struct{ Yes, Voters int }](t, api.request(t, "GET", "projects/"+project+"/proposals", nil, 200))
	if len(proposals) != 1 || proposals[0].Yes != 1 || proposals[0].Voters != 1 {
		t.Fatalf("unexpected governance records: %+v", proposals)
	}
	board := "projects/" + project + "/tasks"
	item := map[string]string{"id": "task", "title": "Add permission tests", "assignee": contributor.address.String()}
	contributorAPI.request(t, "POST", board, item, 403)
	api.request(t, "POST", board, item, 200)
	contributorAPI.request(t, "GET", board, nil, 200)
	contributorAPI.request(t, "POST", board+"/task", map[string]any{"stage": "done", "version": 1}, 403)
	contributorAPI.request(t, "POST", board+"/task", map[string]any{"stage": "working", "version": 1}, 200)
	contributorAPI.request(t, "POST", board+"/task", map[string]any{"stage": "review", "version": 1}, 409)
	contributorAPI.request(t, "POST", board+"/task", map[string]any{"stage": "review", "version": 2}, 200)
	api.request(t, "POST", board+"/task", map[string]any{"stage": "done", "version": 3}, 200)
	api.request(t, "POST", "auth/logout", map[string]string{}, 200)
	api.request(t, "GET", "auth/me", nil, 401)
	t.Log("verified governance snapshots, one ballot per wallet, project board permissions and stale edits, and session revocation")

	treasury := "projects/" + project + "/treasury"
	initial := decodeSmoke[struct{ Vault json.RawMessage }](t, api.request(t, "GET", treasury, nil, 200))
	if string(initial.Vault) != "null" {
		t.Fatalf("expected an unconfigured project vault, got %s", initial.Vault)
	}
	reviewers := owner.address.String() + "," + arbiter.address.String()
	contributor.call(t, false, config.Treasury, "Configure", "", project, reviewers, "2", "2000000", "3600", "0")
	owner.call(t, false, config.Treasury, "Configure", "", project, owner.address.String()+","+owner.address.String(), "2", "2000000", "3600", "0")
	owner.call(t, true, config.Treasury, "Configure", "", project, reviewers, "2", "2000000", "3600", "0")
	owner.call(t, true, config.Treasury, "Deposit", "5000000ugnot", project)
	contributor.call(t, false, config.Treasury, "RequestPayment", "", project, "unapproved", contributor.address.String(), "1500000", evidence.Hash, deadline)

	owner.call(t, true, config.Treasury, "RequestPayment", "", project, "payment", contributor.address.String(), "1500000", evidence.Hash, deadline)
	contributor.call(t, false, config.Treasury, "ApprovePayment", "", project, "payment")
	owner.call(t, true, config.Treasury, "ApprovePayment", "", project, "payment")
	owner.call(t, false, config.Treasury, "ApprovePayment", "", project, "payment")
	owner.call(t, false, config.Treasury, "ExecutePayment", "", project, "payment")
	arbiter.call(t, true, config.Treasury, "ApprovePayment", "", project, "payment")
	before = contributor.balance(t)
	arbiter.call(t, true, config.Treasury, "ExecutePayment", "", project, "payment")
	if delta := contributor.balance(t) - before; delta != 1_500_000 {
		t.Fatalf("expected one 1.5 GNOT treasury payout, got %d ugnot", delta)
	}
	owner.call(t, false, config.Treasury, "ExecutePayment", "", project, "payment")

	owner.call(t, true, config.Treasury, "RequestPayment", "", project, "above-budget", contributor.address.String(), "1000000", evidence.Hash, deadline)
	owner.call(t, true, config.Treasury, "ApprovePayment", "", project, "above-budget")
	arbiter.call(t, true, config.Treasury, "ApprovePayment", "", project, "above-budget")
	owner.call(t, false, config.Treasury, "ExecutePayment", "", project, "above-budget")
	summary := decodeSmoke[struct {
		Vault struct {
			Available string
			Remaining int64
			Required  int
		}
		Payments []struct {
			ID, Status string
			Approvals  []string
		}
	}](t, api.request(t, "GET", treasury, nil, 200))
	if summary.Vault.Available != "3500000" || summary.Vault.Remaining != 500_000 || summary.Vault.Required != 2 ||
		len(summary.Payments) != 2 || summary.Payments[0].Status != "approved" || summary.Payments[1].Status != "paid" ||
		len(summary.Payments[1].Approvals) != 2 {
		t.Fatalf("unexpected treasury accounting: %+v", summary)
	}
	t.Log("verified project vault configuration, distinct wallet approvals, native GNOT payout, and period budget")
	if hook.ID != "" {
		signInSmoke(t, api, owner)
		for attempt := 0; ; attempt++ {
			if bytes.Contains(api.request(t, "GET", hookPath, nil, 200), []byte("VaultPaymentExecuted")) {
				break
			}
			if attempt == 15 {
				t.Fatal("payment event never reached the webhook outbox")
			}
			time.Sleep(time.Second)
		}
		api.request(t, "POST", hookPath+"/"+hook.ID+"/revoke", map[string]string{}, 200)
		t.Log("verified webhook subscription, event queue, key handling and revocation")
	}
}
