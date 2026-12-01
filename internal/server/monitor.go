package server

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"time"

	"github.com/greyw0rks/realm/internal/guard"
)

type Monitor struct {
	Project     string    `json:"project"`
	Target      string    `json:"target"`
	Baseline    string    `json:"baseline"`
	Status      string    `json:"status"`
	Changed     []string  `json:"changed"`
	LastChecked time.Time `json:"lastChecked"`
}

func (s *Server) monitors(w http.ResponseWriter, r *http.Request) {
	project := readID(w, r)
	if project == "" {
		return
	}
	ctx := r.Context()
	point, err := s.Chain.Snapshot(ctx)
	if err != nil {
		fail(w, http.StatusBadGateway, "could not identify the configured chain")
		return
	}
	rows, err := s.store.Query(ctx, `SELECT project,target,baseline,last_status,changed,last_checked
		FROM realm_monitors WHERE anchor=$1 AND project=$2 ORDER BY target`, point.GenesisHash, project)
	if err != nil {
		s.internal(w, err)
		return
	}
	defer rows.Close()
	items := []Monitor{}
	for rows.Next() {
		var item Monitor
		if err := rows.Scan(&item.Project, &item.Target, &item.Baseline, &item.Status, &item.Changed, &item.LastChecked); err != nil {
			s.internal(w, err)
			return
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, items)
}

func (s *Server) createMonitor(w http.ResponseWriter, r *http.Request) {
	project := readID(w, r)
	if project == "" {
		return
	}
	account := s.actor(w, r)
	if account == "" {
		return
	}
	role, ok := s.role(w, r, project, account)
	if !ok {
		return
	}
	if role != "owner" && role != "maintainer" {
		fail(w, http.StatusForbidden, "only project maintainers can register a baseline")
		return
	}
	var input struct{ Hash string }
	if !readJSON(w, r, &input) {
		return
	}
	if !digestPattern.MatchString(input.Hash) {
		fail(w, http.StatusBadRequest, "invalid report hash")
		return
	}
	ctx := r.Context()
	body, err := s.store.artifact(ctx, "report", input.Hash)
	var report guard.Report
	if err != nil || json.Unmarshal(body, &report) != nil || report.Deployment == nil || !report.Deployment.Matches {
		fail(w, http.StatusBadRequest, "use a report that matched the deployed source")
		return
	}
	p, err := s.Chain.Snapshot(ctx)
	if err != nil || p.GenesisHash != report.Deployment.GenesisHash || p.ChainID != report.Deployment.ChainID {
		fail(w, http.StatusBadRequest, "report is from a different chain instance")
		return
	}
	var receipt *struct {
		Source, Target string
		Revoked        bool
	}
	if !s.chainView(w, r, s.Config.Verify, fmt.Sprintf("Read(%q,%q)", project, input.Hash), &receipt) {
		return
	}
	if receipt == nil || receipt.Revoked || receipt.Source != report.SourceHash || receipt.Target != report.Target {
		fail(w, http.StatusBadRequest, "publish an active receipt for this report on the project first")
		return
	}
	_, err = s.store.Exec(ctx, `
		INSERT INTO realm_monitors(anchor,project,target,baseline) VALUES($1,$2,$3,$4)
		ON CONFLICT (anchor,project,target) DO UPDATE
		SET baseline=excluded.baseline,last_status='pending',changed=NULL,last_checked='epoch'
	`, p.GenesisHash, project, report.Target, input.Hash)
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, map[string]string{"status": "pending"})
}

func (s *Server) RunMonitors(ctx context.Context) {
	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			c, cancel := context.WithTimeout(ctx, 30*time.Second)
			s.checkNext(c)
			cancel()
		}
	}
}

func (s *Server) checkNext(ctx context.Context) {
	p, err := s.Chain.Snapshot(ctx)
	if err != nil {
		return
	}
	// Use a short-lived row lock so parallel workers cannot process the same
	// monitor while still allowing writes to unrelated projects.
	tx, err := s.store.Begin(ctx)
	if err != nil {
		return
	}
	defer tx.Rollback(ctx)
	var item Monitor
	err = tx.QueryRow(ctx, `SELECT project,target,baseline FROM realm_monitors
		WHERE anchor=$1 AND last_checked < now() - interval '5 minutes'
		ORDER BY last_checked LIMIT 1 FOR UPDATE SKIP LOCKED`, p.GenesisHash).Scan(&item.Project, &item.Target, &item.Baseline)
	if err != nil {
		return
	}
	var original guard.Report
	var body []byte
	err = tx.QueryRow(ctx, `SELECT body FROM realm_artifacts WHERE kind='report' AND hash=$1`, item.Baseline).Scan(&body)
	status, changed := "unavailable", []string{}
	if err == nil && json.Unmarshal(body, &original) == nil && original.Deployment != nil {
		var receipt *struct{ Revoked bool }
		err = s.Chain.Eval(ctx, s.Config.Verify, fmt.Sprintf("Read(%q,%q)", item.Project, item.Baseline), p.Height, &receipt)
		if err == nil && (receipt == nil || receipt.Revoked) {
			status = "revoked"
		} else if err == nil {
			current := original
			if err = guard.Compare(ctx, s.Chain, &current); err == nil && current.Deployment.GenesisHash == p.GenesisHash {
				changed = changes(original.Deployment, current.Deployment)
				status = "unchanged"
				if len(changed) != 0 {
					status = "changed"
				}
			}
		}
	}
	_, err = tx.Exec(ctx, `UPDATE realm_monitors SET last_status=$1,changed=$2,last_checked=now()
		WHERE anchor=$3 AND project=$4 AND target=$5`, status, changed, p.GenesisHash, item.Project, item.Target)
	if err == nil {
		err = tx.Commit(ctx)
	}
	if err != nil {
		slog.Warn("persist monitor result", "error", err)
	}
}

func changes(baseline, current *guard.Deployment) []string {
	result := []string{}
	if baseline.SourceHash != current.SourceHash {
		result = append(result, "deployed source")
	}
	for path, hash := range baseline.Dependencies {
		if current.Dependencies[path] != hash {
			result = append(result, path)
		}
	}
	for path := range current.Dependencies {
		if _, existed := baseline.Dependencies[path]; !existed {
			result = append(result, path)
		}
	}
	slices.Sort(result)
	return result
}
