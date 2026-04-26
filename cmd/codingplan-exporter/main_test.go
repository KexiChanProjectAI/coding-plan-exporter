package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kexi/coding-plan-exporter/internal/config"
	"github.com/kexi/coding-plan-exporter/internal/httpserver"
	"github.com/kexi/coding-plan-exporter/internal/metrics"
	"github.com/kexi/coding-plan-exporter/internal/poller"
)

func TestEndToEndExporterWithAllProviders(t *testing.T) {
	metrics.ResetAll()
	defer metrics.ResetAll()
	defer func() {
		http.DefaultServeMux = &http.ServeMux{}
	}()
	// Start stub provider servers
	kimiServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"data": map[string]any{
				"monthly": map[string]any{
					"limit":     1000,
					"usage":     500,
					"remaining": 500,
				},
			},
		})
	}))
	defer kimiServer.Close()

	glmServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"data": map[string]any{
				"limits": []map[string]any{
					{"unit": 5, "total": 2000, "used": 800, "remaining": 1200, "type": "tokens"},
				},
			},
		})
	}))
	defer glmServer.Close()

	minimaxServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"data": map[string]any{
				"model_remains": []map[string]any{
					{
						"model_id":                      "test-model",
						"current_interval_total_count":  100,
						"current_interval_remain_count": 80,
						"current_interval_reset_time":   float64(time.Now().Add(time.Hour).Unix()),
						"weekly_total_count":            1000,
						"weekly_remain_count":           900,
					},
				},
			},
		})
	}))
	defer minimaxServer.Close()

	cfg := &config.Config{
		ListenAddress:       "127.0.0.1:0",
		PollIntervalSeconds: 15,
		MetricsBasicAuth: config.BasicAuthConfig{
			Username: "testuser",
			Password: "testpass",
		},
		Accounts: []config.AccountConfig{
			{Name: "kimi-test", Provider: "kimi", APIKey: "key1", BaseURL: kimiServer.URL},
			{Name: "glm-test", Provider: "glm", APIKey: "key2", BaseURL: glmServer.URL},
			{Name: "minimax-test", Provider: "minimax", APIKey: "key3", BaseURL: minimaxServer.URL},
		},
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	p := poller.Start(ctx, cfg)
	defer p.Stop()

	metrics.SetConfigValid(true)
	metrics.SetBuildInfo("test", "test", "test")

	server := httpserver.New(httpserver.Config{
		ListenAddress: "127.0.0.1:0",
		Username:      cfg.MetricsBasicAuth.Username,
		Password:      cfg.MetricsBasicAuth.Password,
	}, p)

	go server.Start()
	defer server.Stop(context.Background())

	time.Sleep(200 * time.Millisecond)

	// Test unauthenticated request
	resp, err := http.Get("http://" + server.Addr() + "/metrics")
	if err != nil {
		t.Fatalf("failed to make request: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", resp.StatusCode)
	}

	// Test authenticated request
	req, _ := http.NewRequest(http.MethodGet, "http://"+server.Addr()+"/metrics", nil)
	req.SetBasicAuth("testuser", "testpass")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("failed to make authenticated request: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	body, _ := io.ReadAll(resp.Body)
	bodyStr := string(body)

	// Check for expected metrics
	if !strings.Contains(bodyStr, "codingplan_scrape_success") {
		t.Errorf("expected codingplan_scrape_success in metrics")
	}
	if !strings.Contains(bodyStr, "codingplan_limit") {
		t.Errorf("expected codingplan_limit in metrics")
	}
	if !strings.Contains(bodyStr, "codingplan_used") {
		t.Errorf("expected codingplan_used in metrics")
	}
	if !strings.Contains(bodyStr, "codingplan_remaining") {
		t.Errorf("expected codingplan_remaining in metrics")
	}
	if !strings.Contains(bodyStr, "kimi-test") {
		t.Errorf("expected kimi-test account in metrics")
	}
	if !strings.Contains(bodyStr, "glm-test") {
		t.Errorf("expected glm-test account in metrics")
	}
	if !strings.Contains(bodyStr, "minimax-test") {
		t.Errorf("expected minimax-test account in metrics")
	}

	// Test healthz without auth
	resp2, err := http.Get("http://" + server.Addr() + "/healthz")
	if err != nil {
		t.Fatalf("failed to get healthz: %v", err)
	}
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("expected healthz 200, got %d", resp2.StatusCode)
	}

	// Test readyz without auth
	resp3, err := http.Get("http://" + server.Addr() + "/readyz")
	if err != nil {
		t.Fatalf("failed to get readyz: %v", err)
	}
	resp3.Body.Close()
	if resp3.StatusCode != http.StatusOK {
		t.Fatalf("expected readyz 200, got %d", resp3.StatusCode)
	}
}

func TestEndToEndExporterServesStaleDataAfterFailure(t *testing.T) {
	metrics.ResetAll()
	defer metrics.ResetAll()

	fail := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fail {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"data": map[string]any{
				"monthly": map[string]any{
					"limit":     1000,
					"usage":     500,
					"remaining": 500,
				},
			},
		})
	}))
	defer server.Close()

	cfg := &config.Config{
		ListenAddress:       "127.0.0.1:0",
		PollIntervalSeconds: 15,
		MetricsBasicAuth: config.BasicAuthConfig{
			Username: "testuser",
			Password: "testpass",
		},
		Accounts: []config.AccountConfig{
			{Name: "stale-test", Provider: "kimi", APIKey: "key1", BaseURL: server.URL},
		},
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	p := poller.Start(ctx, cfg)
	defer p.Stop()

	metrics.SetConfigValid(true)
	metrics.SetBuildInfo("test", "test", "test")

	httpServer := httpserver.New(httpserver.Config{
		ListenAddress: "127.0.0.1:0",
		Username:      cfg.MetricsBasicAuth.Username,
		Password:      cfg.MetricsBasicAuth.Password,
	}, p)

	go httpServer.Start()
	defer httpServer.Stop(context.Background())

	time.Sleep(200 * time.Millisecond)

	req, _ := http.NewRequest(http.MethodGet, "http://"+httpServer.Addr()+"/metrics", nil)
	req.SetBasicAuth("testuser", "testpass")
	resp, _ := http.DefaultClient.Do(req)
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()

	if !strings.Contains(string(body), `codingplan_scrape_success{account="stale-test",provider="kimi"} 1`) {
		t.Fatalf("expected initial scrape_success=1, got:\n%s", string(body))
	}

	fail = true
	p.PollNow()

	time.Sleep(100 * time.Millisecond)

	req2, _ := http.NewRequest(http.MethodGet, "http://"+httpServer.Addr()+"/metrics", nil)
	req2.SetBasicAuth("testuser", "testpass")
	resp2, _ := http.DefaultClient.Do(req2)
	body2, _ := io.ReadAll(resp2.Body)
	resp2.Body.Close()

	bodyStr := string(body2)

	if !strings.Contains(bodyStr, `codingplan_scrape_success{account="stale-test",provider="kimi"} 0`) {
		t.Fatalf("expected stale scrape_success=0, got:\n%s", bodyStr)
	}

	if !strings.Contains(bodyStr, `codingplan_limit{account="stale-test",provider="kimi"`) {
		t.Fatalf("expected stale limit data to remain, got:\n%s", bodyStr)
	}
}
