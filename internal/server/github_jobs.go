package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/greyw0rks/realm/internal/guard"
	"github.com/jackc/pgx/v5"
)

var githubCommit = regexp.MustCompile(`^[a-f0-9]{40}$`)

func (s *Server) githubEvent(w http.ResponseWriter, r *http.Request) {
	if s.github == nil {
		fail(w, http.StatusServiceUnavailable, "GitHub App integration is unavailable")
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		fail(w, http.StatusRequestEntityTooLarge, "GitHub payload exceeds the size limit")
		return
	}
	if !s.github.signed(body, r.Header.Get("X-Hub-Signature-256")) {
		fail(w, http.StatusUnauthorized, "invalid GitHub delivery signature")
		return
	}
	if r.Header.Get("X-GitHub-Event") != "pull_request" {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	var event struct {
		Action       string
		Repository   struct{ ID int64 }
		Installation struct{ ID int64 }
		PR           struct {
			Draft bool
			Head  struct{ SHA string }
		} `json:"pull_request"`
	}
	delivery := r.Header.Get("X-GitHub-Delivery")
	if err := json.Unmarshal(body, &event); err != nil || len(delivery) == 0 || len(delivery) > 128 ||
		event.Repository.ID < 1 || event.Installation.ID < 1 || !githubCommit.MatchString(event.PR.Head.SHA) {
		fail(w, http.StatusBadRequest, "invalid pull request delivery")
		return
	}
	switch event.Action {
	case "opened", "synchronize", "reopened", "ready_for_review":
		if event.PR.Draft {
			w.WriteHeader(http.StatusAccepted)
			return
		}
	default:
		w.WriteHeader(http.StatusAccepted)
		return
	}
	ctx := r.Context()
	point, err := s.Chain.Snapshot(ctx)
	if err != nil {
		fail(w, http.StatusBadGateway, "could not confirm the current Gno network")
		return
	}
	_, err = s.store.Exec(ctx, `INSERT INTO realm_github_jobs(anchor,project,repository_id,installation,sha,delivery)
		SELECT anchor,project,repository_id,installation,$4,$5 FROM realm_github_projects
		WHERE anchor=$1 AND repository_id=$2 AND installation=$3 ON CONFLICT DO NOTHING`, point.GenesisHash,
		event.Repository.ID, event.Installation.ID, event.PR.Head.SHA, delivery)
	if err != nil {
		s.internal(w, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

type githubJob struct {
	id, repoID, installation           int64
	attempt                            int
	repository, directory, target, sha string
}

func (s *Server) runGitHubJob(ctx context.Context, anchor string) {
	if s.github == nil || anchor == "" {
		return
	}
	var job githubJob
	err := s.store.QueryRow(ctx, `WITH next AS (
		SELECT j.id,p.repository,p.directory,p.target FROM realm_github_jobs j JOIN realm_github_projects p
			ON (p.anchor,p.project,p.repository_id,p.installation)=(j.anchor,j.project,j.repository_id,j.installation)
		WHERE j.anchor=$1 AND j.status='pending' AND j.available_at<=now()
		ORDER BY j.available_at,j.id LIMIT 1 FOR UPDATE OF j SKIP LOCKED
	) UPDATE realm_github_jobs j SET attempts=attempts+1,available_at=now()+interval '2 minutes'
		FROM next WHERE j.id=next.id RETURNING j.id,j.repository_id,j.installation,j.sha,j.attempts,
			next.repository,next.directory,next.target`, anchor).
		Scan(&job.id, &job.repoID, &job.installation, &job.sha, &job.attempt, &job.repository, &job.directory, &job.target)
	if errors.Is(err, pgx.ErrNoRows) {
		return
	}
	if err != nil {
		slog.Warn("could not claim GitHub check", "error", err)
		return
	}
	detail, status := "attempt limit reached", "failed"
	if job.attempt <= 6 {
		detail, err = s.github.check(ctx, job)
		if err == nil {
			status = "posted"
		} else {
			detail = err.Error()
			if job.attempt < 6 {
				status = "pending"
			}
		}
	}
	next := time.Now().Add(time.Duration(20*(1<<min(job.attempt, 6))) * time.Second)
	if _, err = s.store.Exec(ctx, `UPDATE realm_github_jobs SET status=$3,detail=$4,available_at=$5
		WHERE id=$1 AND attempts=$2 AND status='pending'`, job.id, job.attempt, status, detail, next); err != nil {
		slog.Warn("could not record GitHub check", "error", err)
	}
}

func (g *githubApp) check(ctx context.Context, job githubJob) (string, error) {
	token, err := g.installationToken(ctx, job.installation, job.repoID, job.repository)
	if err != nil {
		return "", err
	}
	in := guard.Input{Target: job.target, Repository: job.repository, Directory: job.directory, Revision: job.sha}
	files, scanErr := guard.FromGitHubInstallation(ctx, g.client, in, token)
	if guard.RetryableGitHubError(scanErr) {
		return "", scanErr
	}
	var report guard.Report
	if scanErr == nil {
		in.Files = files
		report, scanErr = guard.Analyze(in)
	}
	if ctx.Err() != nil {
		return "", errors.New("GitHub check exceeded its runtime budget")
	}
	conclusion := "success"
	detail := ""
	summary := "Realm Guard ran static checks on the configured Gno package at " + job.sha + "."
	type annotation struct {
		Path    string `json:"path"`
		Start   int    `json:"start_line"`
		End     int    `json:"end_line"`
		Level   string `json:"annotation_level"`
		Message string `json:"message"`
	}
	annotations := []annotation{}
	if scanErr != nil {
		conclusion = "neutral"
		detail = " · " + scanErr.Error()
		summary = "Realm Guard could not read or parse the configured package at this commit. Check the directory and the App's repository access."
	} else {
		summary += fmt.Sprintf(" Found %d findings. Run Gno tests in the repository's CI.", len(report.Findings))
		for _, finding := range report.Findings {
			level := "notice"
			switch finding.Severity {
			case "high", "critical":
				conclusion, level = "failure", "failure"
			case "medium":
				level = "warning"
			}
			if finding.File != "" && finding.Line > 0 && len(annotations) < 50 {
				annotations = append(annotations, annotation{path.Join(job.directory, finding.File), finding.Line, finding.Line, level,
					finding.Message + "\n" + finding.Remediation})
			}
		}
	}
	key := "realm-guard-" + strconv.FormatInt(job.id, 10)
	repo := "/repos/" + job.repository
	var existing struct {
		Runs []struct {
			ID         int64
			ExternalID string `json:"external_id"`
			App        struct{ ID int64 }
		} `json:"check_runs"`
	}
	if err := g.call(ctx, http.MethodGet, repo+"/commits/"+job.sha+"/check-runs?filter=all&per_page=100&check_name="+url.QueryEscape("Realm Guard"), token, nil, &existing); err != nil {
		return "", err
	}
	for _, run := range existing.Runs {
		if run.ExternalID == key && strconv.FormatInt(run.App.ID, 10) == g.id {
			return conclusion + detail, nil
		}
	}
	payload := map[string]any{"name": "Realm Guard", "head_sha": job.sha, "external_id": key, "status": "completed", "conclusion": conclusion,
		"output": map[string]any{"title": "Realm Guard source checks", "summary": strings.TrimSpace(summary), "annotations": annotations}}
	if err := g.call(ctx, http.MethodPost, repo+"/check-runs", token, payload, nil); err != nil {
		return "", err
	}
	return conclusion + detail, nil
}
