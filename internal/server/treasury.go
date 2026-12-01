package server

import (
	"encoding/json"
	"fmt"
	"net/http"
)

func (s *Server) treasury(w http.ResponseWriter, r *http.Request) {
	id := readID(w, r)
	if id == "" {
		return
	}
	page, err := offset(r)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	var data json.RawMessage
	if s.chainView(w, r, s.Config.Treasury, fmt.Sprintf("Overview(%q,%d)", id, page), &data) {
		writeJSON(w, data)
	}
}
