package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/greyw0rks/realm/realmapp"
)

func main() {
	if err := run(); err != nil {
		slog.Error(err.Error())
		os.Exit(1)
	}
}

func run() error {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	app, closeStore, err := realmapp.Open(ctx)
	if err != nil {
		return err
	}
	defer closeStore()
	app.StartWorkers(ctx)

	listen := os.Getenv("REALM_LISTEN")
	if listen == "" {
		listen = "127.0.0.1:7071"
	}
	srv := &http.Server{Addr: listen, Handler: http.TimeoutHandler(app.Handler(), 45*time.Second, "request timed out"),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 50 * time.Second, IdleTimeout: 45 * time.Second, MaxHeaderBytes: 16 * 1024}
	go func() {
		<-ctx.Done()
		c, stop := context.WithTimeout(context.Background(), 6*time.Second)
		defer stop()
		_ = srv.Shutdown(c)
	}()
	slog.Info("Realm API", "listen", srv.Addr, "chain", app.Config.ChainID)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
