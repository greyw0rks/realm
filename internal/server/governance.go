package server

import (
	"encoding/json"
	"fmt"
	"net/http"
)

func (s *Server) proposals(w http.ResponseWriter, r *http.Request) {
	id := readID(w, r)
	if id == "" {
		return
	}
	page, err := offset(r)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	var rows json.RawMessage
	if s.chainView(w, r, s.Config.Governance, fmt.Sprintf("List(%q,%d)", id, page), &rows) {
		writeJSON(w, rows)
	}
}

func (s *Server) voters(w http.ResponseWriter, r *http.Request) {
	id := readID(w, r)
	if id == "" {
		return
	}
	var rows json.RawMessage
	if s.chainView(w, r, s.Config.Governance, fmt.Sprintf("Voters(%q)", id), &rows) {
		writeJSON(w, rows)
	}
}
