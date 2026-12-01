package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/greyw0rks/realm/internal/gnochain"
	"github.com/greyw0rks/realm/internal/guard"
	"github.com/jackc/pgx/v5"
)

var idPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,46}[a-z0-9])?$`)
var digestPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)

type Config struct {
	ChainID        string `json:"chainId"`
	Namespace      string `json:"namespace"`
	Network        string `json:"network"`
	RPC            string `json:"rpc"`
	Web            string `json:"web"`
	Project        string `json:"project"`
	Verify         string `json:"verify"`
	Bounties       string `json:"bounties"`
	Governance     string `json:"governance"`
	Treasury       string `json:"treasury"`
	Assistant      bool   `json:"assistant"`
	PrivateReports bool   `json:"privateReports"`
	Webhooks       bool   `json:"webhooks"`
	GitHubApp      string `json:"githubApp"`
}

type Server struct {
	Chain       gnochain.Chain
	Config      Config
	store       Store
	origin      string
	scans       chan struct{}
	client      *http.Client
	Assistant   *Assistant
	workerToken string
	hooks       *webhookSender
	github      *githubApp
}

func New(chain gnochain.Chain, config Config, db Store, origin string, client *http.Client) *Server {
	config.PrivateReports = true
	return &Server{Chain: chain, Config: config, store: db, origin: origin, scans: make(chan struct{}, 2), client: client}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/config", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, s.Config) })
	mux.HandleFunc("GET /api/health", s.health)
	mux.HandleFunc("POST /api/internal/tick", s.workerTick)
	mux.HandleFunc("GET /api/activity", s.activity)
	mux.HandleFunc("GET /api/kit", s.kitCatalog)
	mux.HandleFunc("GET /api/kit/{id}", s.kitModule)
	mux.HandleFunc("GET /api/organizations", s.organizations)
	mux.HandleFunc("POST /api/organizations", s.createOrganization)
	mux.HandleFunc("GET /api/organizations/{id}", s.organization)
	mux.HandleFunc("POST /api/organizations/accept", s.acceptOrgInvite)
	mux.HandleFunc("POST /api/organizations/{id}/invites", s.issueOrgInvite)
	mux.HandleFunc("POST /api/organizations/{id}/members/{wallet}", s.changeOrgMember)
	mux.HandleFunc("POST /api/organizations/{id}/projects/{project}", s.changeOrgProject)
	mux.HandleFunc("GET /api/projects/{id}/webhooks", s.projectWebhooks)
	mux.HandleFunc("POST /api/projects/{id}/webhooks", s.createWebhook)
	mux.HandleFunc("POST /api/projects/{id}/webhooks/{hook}/revoke", s.revokeWebhook)
	mux.HandleFunc("GET /api/projects/{id}/github", s.githubConnection)
	mux.HandleFunc("POST /api/projects/{id}/github/start", s.startGitHubConnection)
	mux.HandleFunc("POST /api/projects/{id}/github/activate", s.activateGitHubConnection)
	mux.HandleFunc("POST /api/projects/{id}/github/disconnect", s.disconnectGitHub)
	mux.HandleFunc("POST /api/github/events", s.githubEvent)
	mux.HandleFunc("GET /api/projects", s.list(s.Config.Project))
	mux.HandleFunc("GET /api/projects/{id}", s.single(s.Config.Project))
	mux.HandleFunc("GET /api/projects/{id}/access", s.access)
	mux.HandleFunc("GET /api/projects/{id}/receipts", s.receipts)
	mux.HandleFunc("GET /api/projects/{id}/receipts/{hash}", s.receipt)
	mux.HandleFunc("GET /api/projects/{id}/proposals", s.proposals)
	mux.HandleFunc("GET /api/projects/{id}/voters", s.voters)
	mux.HandleFunc("GET /api/projects/{id}/treasury", s.treasury)
	mux.HandleFunc("GET /api/projects/{id}/tasks", s.listTasks)
	mux.HandleFunc("POST /api/projects/{id}/tasks", s.createTask)
	mux.HandleFunc("POST /api/projects/{id}/tasks/{task}", s.moveTask)
	mux.HandleFunc("GET /api/bounties", s.list(s.Config.Bounties))
	mux.HandleFunc("GET /api/bounties/{id}", s.single(s.Config.Bounties))
	mux.HandleFunc("GET /api/bounties/{id}/submissions", s.submissions)
	mux.HandleFunc("POST /api/auth/challenge", s.challenge)
	mux.HandleFunc("POST /api/auth/session", s.createSession)
	mux.HandleFunc("POST /api/auth/logout", s.signOut)
	mux.HandleFunc("GET /api/auth/me", func(w http.ResponseWriter, r *http.Request) {
		if address := s.actor(w, r); address != "" {
			writeJSON(w, map[string]string{"address": address})
		}
	})
	mux.HandleFunc("POST /api/guard/scan", s.scan)
	mux.HandleFunc("POST /api/guard/assistant", s.assist)
	mux.HandleFunc("GET /api/guard/reports", s.privateReports)
	mux.HandleFunc("GET /api/guard/reports/{hash}", s.privateReport)
	mux.HandleFunc("GET /api/guard/reports/{hash}/artifact", s.privateReportArtifact)
	mux.HandleFunc("POST /api/guard/reports/{hash}/publish", s.publishPrivateReport)
	mux.HandleFunc("GET /api/reports/{hash}", s.report)
	mux.HandleFunc("GET /api/artifacts/{kind}/{hash}", s.readArtifact)
	mux.HandleFunc("POST /api/artifacts/{kind}", s.createArtifact)
	mux.HandleFunc("GET /api/projects/{id}/monitors", s.monitors)
	mux.HandleFunc("POST /api/projects/{id}/monitors", s.createMonitor)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.Method == http.MethodPost {
			if origin := r.Header.Get("Origin"); origin != "" && origin != s.origin {
				fail(w, http.StatusForbidden, "origin does not match the Realm console")
				return
			}
			if !strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "application/json") {
				fail(w, http.StatusUnsupportedMediaType, "provide an application/json body")
				return
			}
		}
		mux.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, payload any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(payload)
}

func fail(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}

func readJSON(w http.ResponseWriter, r *http.Request, output any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 512*1024))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(output); err != nil {
		fail(w, http.StatusBadRequest, "invalid request: "+err.Error())
		return false
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		fail(w, http.StatusBadRequest, "provide one JSON object")
		return false
	}
	return true
}

func (s *Server) internal(w http.ResponseWriter, err error) {
	slog.Error("Realm request failed", "error", err)
	fail(w, http.StatusInternalServerError, "Realm could not complete the request")
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	point, err := s.Chain.Snapshot(r.Context())
	if err != nil || s.store.Ping(r.Context()) != nil {
		fail(w, http.StatusServiceUnavailable, "the Gno chain or Realm database is unavailable")
		return
	}
	writeJSON(w, point)
}

func (s *Server) chainView(w http.ResponseWriter, r *http.Request, path, expr string, output any) bool {
	point, err := s.Chain.Snapshot(r.Context())
	if err == nil {
		err = s.Chain.Eval(r.Context(), path, expr, point.Height, output)
	}
	if err != nil {
		slog.Warn("Gno query failed", "path", path, "error", err)
		fail(w, http.StatusBadGateway, "could not read the Realm contract on the configured Gno network")
		return false
	}
	return true
}

func offset(r *http.Request) (int, error) {
	if raw := r.URL.Query().Get("offset"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 || n > 1_000_000 {
			return 0, errors.New("invalid page offset")
		}
		return n, nil
	}
	return 0, nil
}

func (s *Server) list(path string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		page, err := offset(r)
		if err != nil {
			fail(w, http.StatusBadRequest, err.Error())
			return
		}
		var data json.RawMessage
		if s.chainView(w, r, path, fmt.Sprintf("List(%d)", page), &data) {
			writeJSON(w, data)
		}
	}
}

func readID(w http.ResponseWriter, r *http.Request) string {
	id := r.PathValue("id")
	if !idPattern.MatchString(id) {
		fail(w, http.StatusBadRequest, "invalid Realm identifier")
		return ""
	}
	return id
}

func (s *Server) single(path string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := readID(w, r)
		if id == "" {
			return
		}
		var data json.RawMessage
		if s.chainView(w, r, path, fmt.Sprintf("Read(%q)", id), &data) {
			if string(data) == "null" {
				fail(w, http.StatusNotFound, "record was not found on this chain")
				return
			}
			writeJSON(w, data)
		}
	}
}

func (s *Server) role(w http.ResponseWriter, r *http.Request, project, account string) (string, bool) {
	var role string
	ok := s.chainView(w, r, s.Config.Project, fmt.Sprintf("AccessJSON(%q,address(%q))", project, account), &role)
	return role, ok
}

func (s *Server) access(w http.ResponseWriter, r *http.Request) {
	id := readID(w, r)
	if id == "" {
		return
	}
	account := r.URL.Query().Get("address")
	if !validAddress(account) {
		fail(w, http.StatusBadRequest, "invalid wallet address")
		return
	}
	if role, ok := s.role(w, r, id, account); ok {
		writeJSON(w, map[string]string{"role": role})
	}
}

func (s *Server) receipts(w http.ResponseWriter, r *http.Request) {
	id := readID(w, r)
	page, err := offset(r)
	if id == "" {
		return
	}
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	var data json.RawMessage
	if s.chainView(w, r, s.Config.Verify, fmt.Sprintf("List(%q,%d)", id, page), &data) {
		writeJSON(w, data)
	}
}

func (s *Server) receipt(w http.ResponseWriter, r *http.Request) {
	id, hash := readID(w, r), r.PathValue("hash")
	if id == "" {
		return
	}
	if !digestPattern.MatchString(hash) {
		fail(w, http.StatusBadRequest, "invalid report hash")
		return
	}
	var data json.RawMessage
	if s.chainView(w, r, s.Config.Verify, fmt.Sprintf("Read(%q,%q)", id, hash), &data) {
		if string(data) == "null" {
			fail(w, http.StatusNotFound, "receipt was not found on this chain")
			return
		}
		writeJSON(w, data)
	}
}

func (s *Server) submissions(w http.ResponseWriter, r *http.Request) {
	id := readID(w, r)
	if id == "" {
		return
	}
	page, err := offset(r)
	milestone, _ := strconv.Atoi(r.URL.Query().Get("milestone"))
	if err != nil || milestone < 1 || milestone > 8 {
		fail(w, http.StatusBadRequest, "invalid milestone or page offset")
		return
	}
	var data json.RawMessage
	if s.chainView(w, r, s.Config.Bounties, fmt.Sprintf("Submissions(%q,%d,%d)", id, milestone, page), &data) {
		writeJSON(w, data)
	}
}

func (s *Server) scan(w http.ResponseWriter, r *http.Request) {
	wallet := s.actor(w, r)
	if wallet == "" {
		return
	}
	select {
	case s.scans <- struct{}{}:
		defer func() { <-s.scans }()
	default:
		fail(w, http.StatusTooManyRequests, "Guard is processing other reports. Try again in a moment.")
		return
	}
	var payload struct {
		guard.Input
		Visibility string `json:"visibility"`
	}
	if !readJSON(w, r, &payload) {
		return
	}
	if payload.Visibility == "" {
		payload.Visibility = "public"
	}
	if payload.Visibility != "private" && payload.Visibility != "public" {
		fail(w, http.StatusBadRequest, "choose private or public report visibility")
		return
	}
	input := payload.Input
	ctx := r.Context()
	var err error
	switch {
	case !gnochain.ValidPath(input.Target):
		err = errors.New("provide a valid Gno package path")
	case input.Repository != "" && len(input.Files) != 0:
		err = errors.New("choose GitHub or uploaded source")
	case input.Repository != "":
		input.Files, err = guard.FromGitHub(ctx, s.client, input)
	case input.Compare && len(input.Files) == 0:
		var point gnochain.Snapshot
		point, err = s.Chain.Snapshot(ctx)
		if err == nil {
			input.Files, err = s.Chain.Sources(ctx, input.Target, point.Height)
		}
	}
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	report, err := guard.Analyze(input)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	if input.Compare {
		if err := guard.Compare(ctx, s.Chain, &report); err != nil {
			slog.Warn("compare deployment failed", "error", err)
			fail(w, http.StatusBadGateway, "could not capture deployed source and dependencies on this network")
			return
		}
	}
	hash, body, err := guard.Artifact(report)
	if err != nil {
		s.internal(w, err)
		return
	}
	if payload.Visibility == "private" {
		var public bool
		err = s.store.QueryRow(ctx, `WITH saved AS (
			INSERT INTO realm_private_reports(wallet,hash,target,body)
			VALUES ($1,$2,$3,$4) ON CONFLICT DO NOTHING
		) SELECT EXISTS (SELECT 1 FROM realm_artifacts WHERE kind='report' AND hash=$2)`,
			wallet, hash, report.Target, body).Scan(&public)
		if public {
			payload.Visibility = "public"
		}
	} else {
		_, err = s.store.saveArtifact(ctx, "report", body)
	}
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, map[string]any{"hash": hash, "report": json.RawMessage(body), "visibility": payload.Visibility})
}

func (s *Server) serveArtifact(w http.ResponseWriter, r *http.Request, kind, hash string, wrapped bool) {
	if !digestPattern.MatchString(hash) || (kind != "report" && kind != "terms" && kind != "evidence") {
		fail(w, http.StatusBadRequest, "invalid artifact reference")
		return
	}
	body, err := s.store.artifact(r.Context(), kind, hash)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, http.StatusNotFound, "artifact is not stored in this Realm instance")
		return
	}
	if err != nil {
		s.internal(w, err)
		return
	}
	if wrapped {
		writeJSON(w, map[string]any{"hash": hash, "report": json.RawMessage(body)})
		return
	}
	writeArtifact(w, hash, body)
}

func writeArtifact(w http.ResponseWriter, hash string, body []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("ETag", strconv.Quote(hash))
	_, _ = w.Write(body)
}

func (s *Server) report(w http.ResponseWriter, r *http.Request) {
	s.serveArtifact(w, r, "report", r.PathValue("hash"), true)
}

func (s *Server) readArtifact(w http.ResponseWriter, r *http.Request) {
	s.serveArtifact(w, r, r.PathValue("kind"), r.PathValue("hash"), false)
}

type terms struct {
	Description string `json:"description"`
	Acceptance  string `json:"acceptance"`
	Repository  string `json:"repository"`
}

type evidence struct {
	Reference string `json:"reference"`
	Notes     string `json:"notes"`
}

func (s *Server) createArtifact(w http.ResponseWriter, r *http.Request) {
	if s.actor(w, r) == "" {
		return
	}
	var artifact any
	kind := r.PathValue("kind")
	switch kind {
	case "terms":
		input := terms{}
		if !readJSON(w, r, &input) {
			return
		}
		if strings.TrimSpace(input.Description) == "" || strings.TrimSpace(input.Acceptance) == "" ||
			len(input.Description) > 5000 || len(input.Acceptance) > 3000 || len(input.Repository) > 500 {
			fail(w, http.StatusBadRequest, "provide a description and acceptance criteria within the length limits")
			return
		}
		artifact = input
	case "evidence":
		input := evidence{}
		if !readJSON(w, r, &input) {
			return
		}
		if strings.TrimSpace(input.Reference) == "" || len(input.Reference) > 500 || len(input.Notes) > 2500 {
			fail(w, http.StatusBadRequest, "provide a short work reference and optional notes")
			return
		}
		artifact = input
	default:
		fail(w, http.StatusBadRequest, "unsupported artifact kind")
		return
	}
	body, err := json.Marshal(artifact)
	if err != nil {
		s.internal(w, err)
		return
	}
	hash, err := s.store.saveArtifact(r.Context(), kind, body)
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, map[string]string{"hash": hash})
}
