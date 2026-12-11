package gateway

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestHealthLoopsStopOnContextCancel(t *testing.T) {
	g := testGateway(t, []string{"http://127.0.0.1:1"}, 10, 10)
	g.cfg.HealthInterval = Duration(time.Millisecond)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	g.StartHealthChecks(ctx)
	go func() {
		for g.healthLoops.Load() != 0 {
			time.Sleep(time.Millisecond)
		}
		close(done)
	}()
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("health-check loop did not exit")
	}
}

func TestGatewayServerGracefulShutdown(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	defer up.Close()
	g := testGateway(t, []string{up.URL}, 10, 10)
	s := httptest.NewServer(g.Handler())
	resp, err := http.Get(s.URL + "/api")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := s.Config.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := http.Get(s.URL + "/healthz"); err == nil {
		t.Fatal("server accepted request after shutdown")
	}
}
