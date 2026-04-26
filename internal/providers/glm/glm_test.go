package glm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGLMProviderNormalizesKnownUnits(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/monitor/usage/quota/limit", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-api-key" {
			t.Errorf("expected Authorization header, got %s", r.Header.Get("Authorization"))
		}
		resp := glmResponse{
			Data: struct {
				Limits []glmLimit `json:"limits"`
			}{
				Limits: []glmLimit{
					{Unit: 3, Total: 1000, Used: 500, Remaining: 500, Type: "tokens"},
					{Unit: 5, Total: 10000, Used: 2000, Remaining: 8000, Type: "tool_calls"},
					{Unit: 6, Total: 70000, Used: 10000, Remaining: 60000, Type: "tokens"},
				},
			},
		}
		json.NewEncoder(w).Encode(resp)
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	client := NewClient(server.URL, "test-api-key", "test-account")
	records, err := client.Fetch(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(records) != 3 {
		t.Fatalf("expected 3 records, got %d", len(records))
	}

	windows := map[string]bool{}
	resources := map[string]bool{}
	for _, rec := range records {
		windows[rec.Window] = true
		resources[rec.Resource] = true
		if rec.Provider != "glm" {
			t.Errorf("expected provider glm, got %s", rec.Provider)
		}
		if rec.Account != "test-account" {
			t.Errorf("expected account test-account, got %s", rec.Account)
		}
		if !rec.ScrapeSuccess {
			t.Errorf("expected ScrapeSuccess=true, got false")
		}
	}
	if !windows["rolling_5h"] {
		t.Errorf("expected rolling_5h window")
	}
	if !windows["monthly"] {
		t.Errorf("expected monthly window")
	}
	if !windows["rolling_7d"] {
		t.Errorf("expected rolling_7d window")
	}
	if !resources["tokens"] {
		t.Errorf("expected tokens resource")
	}
	if !resources["tool_calls"] {
		t.Errorf("expected tool_calls resource")
	}
}

func TestGLMProviderSkipsUnknownUnit(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/monitor/usage/quota/limit", func(w http.ResponseWriter, r *http.Request) {
		resp := glmResponse{
			Data: struct {
				Limits []glmLimit `json:"limits"`
			}{
				Limits: []glmLimit{
					{Unit: 3, Total: 1000, Used: 500, Remaining: 500, Type: "tokens"},
					{Unit: 99, Total: 100, Used: 10, Remaining: 90, Type: "unknown"},
				},
			},
		}
		json.NewEncoder(w).Encode(resp)
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	client := NewClient(server.URL, "test-api-key", "test-account")
	records, err := client.Fetch(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("expected 1 record (unknown unit skipped), got %d", len(records))
	}
	if records[0].Window != "rolling_5h" {
		t.Errorf("expected rolling_5h window, got %s", records[0].Window)
	}
	if records[0].Resource != "tokens" {
		t.Errorf("expected tokens resource, got %s", records[0].Resource)
	}
}

func TestGLMProviderHTTPError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/monitor/usage/quota/limit", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	client := NewClient(server.URL, "test-api-key", "test-account")
	records, err := client.Fetch(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("expected 1 error record, got %d", len(records))
	}
	if records[0].ScrapeSuccess {
		t.Errorf("expected ScrapeSuccess=false")
	}
	if records[0].ScrapeError == "" {
		t.Errorf("expected non-empty ScrapeError")
	}
}

func TestGLMProviderParseError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/monitor/usage/quota/limit", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("invalid json"))
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	client := NewClient(server.URL, "test-api-key", "test-account")
	records, err := client.Fetch(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("expected 1 error record, got %d", len(records))
	}
	if records[0].ScrapeSuccess {
		t.Errorf("expected ScrapeSuccess=false")
	}
}