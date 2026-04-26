package httpserver

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

type mockReadyChecker struct {
	ready bool
}

func (m *mockReadyChecker) IsReady() bool {
	return m.ready
}

func TestMetricsRequiresAuth(t *testing.T) {
	cfg := Config{
		ListenAddress: ":9108",
		Username:     "admin",
		Password:     "secret",
	}

	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	rec := httptest.NewRecorder()

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		withBasicAuth(cfg.Username, cfg.Password, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		})).ServeHTTP(w, r)
	})
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", rec.Code)
	}
}

func TestHealthzNoAuth(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()

	healthzHandler(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rec.Code)
	}
	if rec.Body.String() != "OK" {
		t.Errorf("expected body 'OK', got %s", rec.Body.String())
	}
}

func TestReadyzReflectsPollerState(t *testing.T) {
	tests := []struct {
		name       string
		ready      bool
		wantStatus int
	}{
		{
			name:       "not ready returns 503",
			ready:      false,
			wantStatus: http.StatusServiceUnavailable,
		},
		{
			name:       "ready returns 200",
			ready:      true,
			wantStatus: http.StatusOK,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ready := &mockReadyChecker{ready: tt.ready}
			handler := withReadiness(ready, readyzHandler)

			req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Errorf("expected %d, got %d", tt.wantStatus, rec.Code)
			}
		})
	}
}
