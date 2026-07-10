package repository

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

func newTestRequest(t *testing.T) *http.Request {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, "https://api.example.com/v1/messages", nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	return req
}

func TestApplyCustomHeaders_GlobalOnly(t *testing.T) {
	s := &httpUpstreamService{cfg: &config.Config{}}
	s.cfg.Gateway.UpstreamCustomHeaders = map[string]string{"X-Forwarded-For": "1.2.3.4"}

	req := newTestRequest(t)
	s.applyCustomHeaders(req)

	if got := req.Header.Get("X-Forwarded-For"); got != "1.2.3.4" {
		t.Fatalf("global header not applied, got %q", got)
	}
}

func TestApplyCustomHeaders_PerAccountOverridesGlobal(t *testing.T) {
	s := &httpUpstreamService{cfg: &config.Config{}}
	s.cfg.Gateway.UpstreamCustomHeaders = map[string]string{"X-Forwarded-For": "1.2.3.4"}

	req := newTestRequest(t)
	ctx := service.WithUpstreamCustomHeaders(req.Context(), map[string]string{"X-Forwarded-For": "9.9.9.9"})
	req = req.WithContext(ctx)
	s.applyCustomHeaders(req)

	if got := req.Header.Get("X-Forwarded-For"); got != "9.9.9.9" {
		t.Fatalf("per-account override failed, got %q", got)
	}
}

func TestApplyCustomHeaders_EmptyValueDeletes(t *testing.T) {
	s := &httpUpstreamService{cfg: &config.Config{}}
	s.cfg.Gateway.UpstreamCustomHeaders = map[string]string{"X-Forwarded-For": "1.2.3.4"}

	req := newTestRequest(t)
	// 账号级把全局头清空 -> 删除
	ctx := service.WithUpstreamCustomHeaders(req.Context(), map[string]string{"X-Forwarded-For": ""})
	req = req.WithContext(ctx)
	s.applyCustomHeaders(req)

	if got := req.Header.Get("X-Forwarded-For"); got != "" {
		t.Fatalf("expected header deleted, got %q", got)
	}
}

func TestApplyCustomHeaders_ProtectedHeadersSkipped(t *testing.T) {
	s := &httpUpstreamService{cfg: &config.Config{}}
	s.cfg.Gateway.UpstreamCustomHeaders = map[string]string{
		"Authorization": "Bearer attacker",
		"X-Api-Key":     "leaked",
		"X-Real-IP":     "5.6.7.8",
	}

	req := newTestRequest(t)
	req.Header.Set("Authorization", "Bearer real")
	req.Header.Set("x-api-key", "real-key")
	s.applyCustomHeaders(req)

	if got := req.Header.Get("Authorization"); got != "Bearer real" {
		t.Fatalf("Authorization must not be overridden, got %q", got)
	}
	if got := req.Header.Get("x-api-key"); got != "real-key" {
		t.Fatalf("x-api-key must not be overridden, got %q", got)
	}
	if got := req.Header.Get("X-Real-IP"); got != "5.6.7.8" {
		t.Fatalf("non-protected custom header should apply, got %q", got)
	}
}

func TestApplyCustomHeaders_NoConfigNoContext(t *testing.T) {
	s := &httpUpstreamService{cfg: &config.Config{}}
	req := newTestRequest(t)
	// 不应 panic，也不应改动任何头
	s.applyCustomHeaders(req)
	if len(req.Header) != 0 {
		t.Fatalf("expected no headers, got %v", req.Header)
	}
}

func TestHTTPUpstreamDo_SendsPerAccountCustomHeaders(t *testing.T) {
	got := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got <- r.Header.Get("X-Forwarded-For")
		_, _ = w.Write([]byte("ok"))
	}))
	defer server.Close()

	s := NewHTTPUpstream(&config.Config{})
	req, err := http.NewRequest(http.MethodPost, server.URL, nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req = req.WithContext(service.WithUpstreamCustomHeaders(req.Context(), map[string]string{
		"X-Forwarded-For": "13.115.232.238",
	}))

	resp, err := s.Do(req, "", 123, 1)
	if err != nil {
		t.Fatalf("upstream do: %v", err)
	}
	defer resp.Body.Close()

	select {
	case value := <-got:
		if value != "13.115.232.238" {
			t.Fatalf("upstream did not receive per-account custom header, got %q", value)
		}
	case <-time.After(time.Second):
		t.Fatalf("upstream did not receive request")
	}
}
