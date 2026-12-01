package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
)

type savedReport struct {
	Hash      string    `json:"hash"`
	Target    string    `json:"target"`
	CreatedAt time.Time `json:"createdAt"`
	Public    bool      `json:"public"`
}

func (s *Server) privateReports(w http.ResponseWriter, r *http.Request) {
	wallet := s.actor(w, r)
	if wallet == "" {
		return
	}
	page, err := offset(r)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	rows, err := s.store.Query(r.Context(), `SELECT p.hash,p.target,p.created_at,
		EXISTS (SELECT 1 FROM realm_artifacts a WHERE a.kind='report' AND a.hash=p.hash)
		FROM realm_private_reports p WHERE p.wallet=$1
		ORDER BY p.created_at DESC,p.hash LIMIT 20 OFFSET $2`, wallet, page)
	if err != nil {
		s.internal(w, err)
		return
	}
	defer rows.Close()
	reports := make([]savedReport, 0, 20)
	for rows.Next() {
		var report savedReport
		if err := rows.Scan(&report.Hash, &report.Target, &report.CreatedAt, &report.Public); err != nil {
			s.internal(w, err)
			return
		}
		reports = append(reports, report)
	}
	if err := rows.Err(); err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, reports)
}

func (s *Server) ownedReport(w http.ResponseWriter, r *http.Request) (hash string, body []byte, visibility string) {
	wallet := s.actor(w, r)
	if wallet == "" {
		return "", nil, ""
	}
	hash = r.PathValue("hash")
	if !digestPattern.MatchString(hash) {
		fail(w, http.StatusBadRequest, "invalid report hash")
		return "", nil, ""
	}
	var public bool
	err := s.store.QueryRow(r.Context(), `SELECT p.body,
		EXISTS (SELECT 1 FROM realm_artifacts a WHERE a.kind='report' AND a.hash=p.hash)
		FROM realm_private_reports p WHERE p.wallet=$1 AND p.hash=$2`, wallet, hash).Scan(&body, &public)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, http.StatusNotFound, "report is unavailable for this wallet")
		return "", nil, ""
	}
	if err != nil {
		s.internal(w, err)
		return "", nil, ""
	}
	if public {
		return hash, body, "public"
	}
	return hash, body, "private"
}

func (s *Server) privateReport(w http.ResponseWriter, r *http.Request) {
	if hash, body, visibility := s.ownedReport(w, r); body != nil {
		writeJSON(w, map[string]any{"hash": hash, "report": json.RawMessage(body), "visibility": visibility})
	}
}

func (s *Server) privateReportArtifact(w http.ResponseWriter, r *http.Request) {
	if hash, body, _ := s.ownedReport(w, r); body != nil {
		writeArtifact(w, hash, body)
	}
}

func (s *Server) publishPrivateReport(w http.ResponseWriter, r *http.Request) {
	hash, body, _ := s.ownedReport(w, r)
	if body == nil {
		return
	}
	var payload struct{ Confirm bool }
	if !readJSON(w, r, &payload) {
		return
	}
	if !payload.Confirm {
		fail(w, http.StatusBadRequest, "confirm public report publication")
		return
	}
	if _, err := s.store.saveArtifact(r.Context(), "report", body); err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, map[string]any{"hash": hash, "report": json.RawMessage(body), "visibility": "public"})
}
