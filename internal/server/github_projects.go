package server

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/greyw0rks/realm/internal/gnochain"
	"github.com/greyw0rks/realm/internal/guard"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func (s *Server) githubConnection(w http.ResponseWriter, r *http.Request) {
	anchor, project, ok := s.hookAccess(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	var state json.RawMessage
	err := s.store.QueryRow(ctx, `SELECT jsonb_build_object('repository',repository,'directory',directory,
		'target',target,'active',installation IS NOT NULL)
		FROM realm_github_projects WHERE (anchor,project)=($1,$2)`, anchor, project).Scan(&state)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		s.internal(w, err)
		return
	}
	var jobs json.RawMessage
	err = s.store.QueryRow(ctx, `SELECT COALESCE(jsonb_agg(record ORDER BY id DESC),'[]'::jsonb) FROM (
		SELECT id,jsonb_build_object('id',id::text,'sha',sha,'status',status,'detail',detail) AS record
		FROM realm_github_jobs WHERE (anchor,project)=($1,$2) ORDER BY id DESC LIMIT 15
	) recent`, anchor, project).Scan(&jobs)
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, map[string]any{"connection": state, "jobs": jobs})
}

func (s *Server) githubOwner(w http.ResponseWriter, r *http.Request) (string, string, bool) {
	if s.github == nil {
		fail(w, http.StatusServiceUnavailable, "GitHub App integration is unavailable")
		return "", "", false
	}
	project := readID(w, r)
	if project == "" {
		return "", "", false
	}
	anchor, _, role, ok := s.taskAccess(w, r, project)
	if !ok {
		return "", "", false
	}
	if role != "owner" {
		fail(w, http.StatusForbidden, "GitHub repository connections require the project owner")
		return "", "", false
	}
	return anchor, project, true
}

func (s *Server) startGitHubConnection(w http.ResponseWriter, r *http.Request) {
	anchor, project, ok := s.githubOwner(w, r)
	if !ok {
		return
	}
	var input struct{ Repository, Directory, Target string }
	if !readJSON(w, r, &input) {
		return
	}
	if !guard.ValidGitHubSource(input.Repository, input.Directory) || !gnochain.ValidPath(input.Target) {
		fail(w, http.StatusBadRequest, "provide owner/repository, a package directory, and a Gno path")
		return
	}
	nonce, err := randomToken()
	if err != nil {
		s.internal(w, err)
		return
	}
	tag, err := s.store.Exec(r.Context(), `INSERT INTO realm_github_projects(anchor,project,repository,directory,target,claim_hash,claim_expires_at)
		VALUES($1,$2,$3,$4,$5,$6,now()+interval '1 day') ON CONFLICT (anchor,project) DO UPDATE SET
		repository=$3,directory=$4,target=$5,claim_hash=$6,claim_expires_at=EXCLUDED.claim_expires_at
		WHERE realm_github_projects.installation IS NULL`, anchor, project,
		input.Repository, input.Directory, input.Target, guard.Digest([]byte(nonce)))
	if err != nil {
		s.internal(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		fail(w, http.StatusConflict, "disconnect the current repository before creating a new connection")
		return
	}
	writeJSON(w, map[string]string{"proof": nonce, "path": ".github/realm-project"})
}

func (s *Server) activateGitHubConnection(w http.ResponseWriter, r *http.Request) {
	anchor, project, ok := s.githubOwner(w, r)
	if !ok {
		return
	}
	var input struct{ Installation string }
	if !readJSON(w, r, &input) {
		return
	}
	install, err := strconv.ParseInt(input.Installation, 10, 64)
	if err != nil || install < 1 {
		fail(w, http.StatusBadRequest, "provide the GitHub App installation ID")
		return
	}
	ctx := r.Context()
	var repo, claim string
	err = s.store.QueryRow(ctx, `SELECT repository,claim_hash FROM realm_github_projects
		WHERE (anchor,project)=($1,$2) AND installation IS NULL AND claim_expires_at>now()`, anchor, project).
		Scan(&repo, &claim)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, http.StatusConflict, "create a new repository proof first")
		return
	}
	if err != nil {
		s.internal(w, err)
		return
	}
	token, err := s.github.installationToken(ctx, install, 0, repo)
	var metadata struct {
		ID       int64
		FullName string `json:"full_name"`
	}
	if err == nil {
		err = s.github.call(ctx, http.MethodGet, "/repos/"+repo, token, nil, &metadata)
	}
	if err != nil || metadata.ID < 1 || !strings.EqualFold(metadata.FullName, repo) {
		fail(w, http.StatusBadRequest, "GitHub installation does not grant access to this repository")
		return
	}
	var file struct{ Content, Encoding string }
	err = s.github.call(ctx, http.MethodGet, "/repos/"+repo+"/contents/.github/realm-project", token, nil, &file)
	code, decodeErr := base64.StdEncoding.DecodeString(file.Content)
	if err != nil || decodeErr != nil || file.Encoding != "base64" || guard.Digest([]byte(strings.TrimSpace(string(code)))) != claim {
		fail(w, http.StatusBadRequest, "commit the current proof as .github/realm-project on the default branch")
		return
	}
	tag, err := s.store.Exec(ctx, `UPDATE realm_github_projects SET repository=$3,installation=$4,repository_id=$5,claim_hash=''
		WHERE (anchor,project)=($1,$2) AND installation IS NULL AND claim_hash=$6 AND claim_expires_at>now()`,
		anchor, project, metadata.FullName, install, metadata.ID, claim)
	var dbErr *pgconn.PgError
	if errors.As(err, &dbErr) && dbErr.Code == "23505" {
		fail(w, http.StatusConflict, "this repository is already linked")
	} else if err != nil {
		s.internal(w, err)
	} else if tag.RowsAffected() == 0 {
		fail(w, http.StatusConflict, "repository proof changed during activation")
	} else {
		writeJSON(w, map[string]bool{"active": true})
	}
}

func (s *Server) disconnectGitHub(w http.ResponseWriter, r *http.Request) {
	anchor, project, ok := s.githubOwner(w, r)
	if !ok || !readJSON(w, r, &struct{}{}) {
		return
	}
	_, err := s.store.Exec(r.Context(), `WITH disconnected AS (
		DELETE FROM realm_github_projects WHERE (anchor,project)=($1,$2) RETURNING project
	) UPDATE realm_github_jobs SET status='disconnected' WHERE anchor=$1 AND project IN (SELECT project FROM disconnected)
		AND status='pending'`, anchor, project)
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, map[string]bool{"active": false})
}
