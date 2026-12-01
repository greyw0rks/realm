package server

import (
	"context"
	"crypto/subtle"
	"errors"
	"log/slog"
	"net/http"
	"sync"
	"time"
)

func (s *Server) SetWorkerToken(token string) error {
	if token != "" && !digestPattern.MatchString(token) {
		return errors.New("REALM_WORKER_TOKEN must contain 64 lowercase hexadecimal characters")
	}
	s.workerToken = token
	return nil
}

func (s *Server) StartWorkers(ctx context.Context) {
	go s.RunMonitors(ctx)
	go s.RunActivityIndex(ctx)
	if s.hooks != nil || s.github != nil {
		go func() {
			ticker := time.NewTicker(3 * time.Second)
			defer ticker.Stop()
			for {
				s.processQueues(ctx)
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
				}
			}
		}()
	}
}

func (s *Server) processQueues(ctx context.Context) {
	if s.hooks == nil && s.github == nil {
		return
	}
	work, done := context.WithTimeout(ctx, 23*time.Second)
	defer done()
	point, err := s.Chain.Snapshot(work)
	if err != nil {
		slog.Warn("integration queue retry", "error", err)
		return
	}
	var wait sync.WaitGroup
	wait.Go(func() { s.deliverProjectHooks(work, point.GenesisHash) })
	wait.Go(func() { s.runGitHubJob(work, point.GenesisHash) })
	wait.Wait()
}

func (s *Server) workerTick(w http.ResponseWriter, r *http.Request) {
	if s.workerToken == "" {
		fail(w, http.StatusNotFound, "worker endpoint is unavailable")
		return
	}
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+s.workerToken)) != 1 {
		fail(w, http.StatusUnauthorized, "worker authorization required")
		return
	}
	index, stop := context.WithTimeout(r.Context(), 14*time.Second)
	err := s.indexBatch(index)
	stop()
	if err != nil {
		slog.Warn("scheduled activity index retry", "error", err)
	}
	var wait sync.WaitGroup
	wait.Go(func() {
		monitor, done := context.WithTimeout(r.Context(), 12*time.Second)
		defer done()
		s.checkNext(monitor)
	})
	wait.Go(func() { s.processQueues(r.Context()) })
	wait.Wait()
	writeJSON(w, map[string]bool{"indexed": err == nil})
}
