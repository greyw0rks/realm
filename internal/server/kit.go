package server

import (
	"net/http"

	"github.com/greyw0rks/realm/internal/guard"
	"github.com/greyw0rks/realm/kit"
)

func (s *Server) kitCatalog(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, map[string]any{"namespace": s.Config.Namespace, "modules": kit.Modules()})
}

func (s *Server) kitModule(w http.ResponseWriter, r *http.Request) {
	module, ok := kit.Find(r.PathValue("id"))
	if !ok {
		fail(w, http.StatusNotFound, "Kit module does not exist")
		return
	}
	point, err := s.Chain.Snapshot(r.Context())
	if err != nil {
		fail(w, http.StatusBadGateway, "could not read the configured Gno network")
		return
	}
	target := module.Path(s.Config.Namespace)
	files, err := s.Chain.Sources(r.Context(), target, point.Height)
	if err != nil {
		fail(w, http.StatusBadGateway, "could not read deployed Kit source")
		return
	}
	source, ok := files[module.ID+".gno"]
	if !ok {
		fail(w, http.StatusBadGateway, "deployed module has an unexpected source layout")
		return
	}
	writeJSON(w, map[string]any{
		"path": target, "source": source, "sourceHash": guard.SourceHash(files), "height": point.Height,
	})
}
