package server

import (
	"context"
	"crypto"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type providerTransport func(*http.Request) (*http.Response, error)

func (f providerTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestSignedProjectWebhook(t *testing.T) {
	srv := &Server{}
	if err := srv.SetWebhookKey(strings.Repeat("1", 64)); err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{"http://hooks.example.com", "https://127.0.0.1/receive", "https://[::1]",
		"https://10.0.0.8", "https://user@hooks.example.com", "https://[::ffff:10.0.0.8]", "https://hooks.example.com:8080"} {
		if _, err := callbackURL(raw); err == nil {
			t.Errorf("unexpectedly accepted %s", raw)
		}
	}
	body := []byte(`{"kind":"ProjectRegistered"}`)
	called := false
	srv.hooks.client.Transport = providerTransport(func(req *http.Request) (*http.Response, error) {
		called = true
		data, _ := io.ReadAll(req.Body)
		if string(data) != string(body) || req.Method != "POST" || req.Header.Get("X-Realm-Delivery") != "42" {
			t.Errorf("unexpected webhook request: %s %q", req.Method, data)
		}
		mac := hmac.New(sha256.New, srv.hooks.signingKey("anchor", "hook"))
		mac.Write([]byte(req.Header.Get("X-Realm-Timestamp") + ".42."))
		mac.Write(data)
		if want := "sha256=" + hex.EncodeToString(mac.Sum(nil)); req.Header.Get("X-Realm-Signature") != want {
			t.Error("delivery did not sign the exact body and metadata")
		}
		return &http.Response{StatusCode: 204, Body: io.NopCloser(strings.NewReader(""))}, nil
	})
	if status := srv.hooks.send(t.Context(), hookDelivery{id: 42, anchor: "anchor", hook: "hook",
		url: "https://hooks.example.com/events", body: body}); status != 204 || !called {
		t.Fatalf("delivery status was %d, called=%v", status, called)
	}
}

func TestGitHubAppCheck(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	app := &githubApp{id: "17", key: key, secret: []byte("fixture-signing-secret")}
	const sha = "1111111111111111111111111111111111111111"
	created, exists := 0, false
	app.client = &http.Client{Transport: providerTransport(func(req *http.Request) (*http.Response, error) {
		if req.URL.Host != "api.github.com" {
			t.Fatal("sent installation credential to another host")
		}
		data, status := "", 200
		auth := strings.TrimPrefix(req.Header.Get("Authorization"), "Bearer ")
		if req.URL.Path == "/app/installations/15/access_tokens" {
			pieces := strings.Split(auth, ".")
			if len(pieces) != 3 {
				t.Fatal("missing signed App JWT")
			}
			digest := sha256.Sum256([]byte(strings.Join(pieces[:2], ".")))
			sig, err := base64.RawURLEncoding.DecodeString(pieces[2])
			if err != nil || rsa.VerifyPKCS1v15(&key.PublicKey, crypto.SHA256, digest[:], sig) != nil {
				t.Fatal("invalid App JWT")
			}
			data = `{"token":"installation-fixture"}`
			status = 201
		} else {
			if auth != "installation-fixture" {
				t.Fatal("GitHub request was not scoped to its installation")
			}
			switch req.URL.Path {
			case "/repos/test/project/contents/contracts/":
				data = `[{"name":"fixture.gno","type":"file"}]`
			case "/repos/test/project/contents/contracts/fixture.gno":
				data = `{"encoding":"base64","content":"` + base64.StdEncoding.EncodeToString([]byte("package fixture\nfunc Value() int { return 1 }\n")) + `"}`
			case "/repos/test/project/commits/" + sha + "/check-runs":
				data = `{"check_runs":[]}`
				if exists {
					data = `{"check_runs":[{"id":2,"external_id":"realm-guard-93","app":{"id":17}}]}`
				}
			case "/repos/test/project/check-runs":
				var check map[string]any
				if req.Method != "POST" || json.NewDecoder(req.Body).Decode(&check) != nil ||
					check["head_sha"] != sha || check["external_id"] != "realm-guard-93" || check["conclusion"] != "success" {
					t.Fatalf("invalid check payload: %+v", check)
				}
				created++
				exists = true
				status, data = 201, "{}"
			default:
				t.Fatalf("unexpected GitHub path %s", req.URL.Path)
			}
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(data))}, nil
	})}
	job := githubJob{id: 93, repoID: 81, installation: 15, repository: "test/project", directory: "contracts",
		target: "gno.land/p/test/fixture/v1", sha: sha}
	for range 2 {
		if outcome, err := app.check(context.Background(), job); err != nil || outcome != "success" {
			t.Fatalf("check outcome %q, error %v", outcome, err)
		}
	}
	if created != 1 {
		t.Fatalf("expected one GitHub check, created %d", created)
	}
	s := &Server{github: app}
	body := []byte("{}")
	for _, tc := range []struct {
		signature string
		status    int
	}{{"sha256=x", 401}, {"sha256=" + hex.EncodeToString(webhookMAC(app.secret, body)), 202}} {
		req := httptest.NewRequest(http.MethodPost, "/api/github/events", strings.NewReader(string(body)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-GitHub-Event", "ping")
		req.Header.Set("X-Hub-Signature-256", tc.signature)
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, req)
		if w.Code != tc.status {
			t.Errorf("expected delivery response %d, got %d", tc.status, w.Code)
		}
	}
}
