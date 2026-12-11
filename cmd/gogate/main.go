package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/0xyz-exe/gogate/internal/gateway"
)

func main() {
	config := flag.String("config", "config.json", "path to JSON configuration")
	flag.Parse()
	c, err := gateway.LoadConfig(*config)
	if err != nil {
		slog.Error("invalid configuration", "error", err)
		os.Exit(2)
	}
	g, err := gateway.New(c, slog.Default())
	if err != nil {
		slog.Error("initialize gateway", "error", err)
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	g.StartHealthChecks(ctx)
	s := &http.Server{Addr: c.Listen, Handler: g.Handler(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: c.RequestTimeout.Value(), WriteTimeout: c.RequestTimeout.Value() + 5*time.Second, IdleTimeout: c.IdleTimeout.Value()}
	done := make(chan error, 1)
	go func() { done <- s.ListenAndServe() }()
	select {
	case err := <-done:
		if !errors.Is(err, http.ErrServerClosed) {
			slog.Error("server failed", "error", err)
			os.Exit(1)
		}
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := s.Shutdown(shutdown); err != nil {
			slog.Error("graceful shutdown failed", "error", err)
			_ = s.Close()
		}
		err := <-done
		if !errors.Is(err, http.ErrServerClosed) {
			slog.Error("server failed during shutdown", "error", err)
			os.Exit(1)
		}
	}
}
