package kimi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestKimiProviderNormalizesMonthlyWindow(t *testing.T) {
	respPayload := map[string]any{
		"data": map[string]any{
			"monthly": map[string]any{
				"limit":     1000.0,
				"usage":     500.0,
				"remaining": 500.0,
			},
		},
	}
	payloadBytes, _ := json.Marshal(respPayload)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("expected GET, got %s", r.Method)
		}
		if r.URL.Path != "/coding/v1/usages" {
			t.Errorf("expected /coding/v1/usages, got %s", r.URL.Path)
		}
		auth := r.Header.Get("Authorization")
		if auth != "Bearer test-api-key" {
			t.Errorf("expected Bearer token, got %s", auth)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write(payloadBytes)
	}))
	defer srv.Close()

	cli := NewClient(srv.URL, "test-api-key", "test-account")
	records, err := cli.Fetch(context.Background())
	if err != nil {
		t.Fatalf("Fetch returned unexpected error: %v", err)
	}

	if len(records) != 1 {
		t.Fatalf("expected 1 record, got %d", len(records))
	}

	rec := records[0]
	if rec.Provider != "kimi" {
		t.Errorf("Provider: expected kimi, got %s", rec.Provider)
	}
	if rec.Account != "test-account" {
		t.Errorf("Account: expected test-account, got %s", rec.Account)
	}
	if rec.Resource != "requests" {
		t.Errorf("Resource: expected requests, got %s", rec.Resource)
	}
	if rec.Window != "monthly" {
		t.Errorf("Window: expected monthly, got %s", rec.Window)
	}
	if rec.Unlimited {
		t.Error("Unlimited: expected false, got true")
	}
	if rec.ScrapeSuccess != true {
		t.Error("ScrapeSuccess: expected true, got false")
	}
	if rec.ScrapeError != "" {
		t.Errorf("ScrapeError: expected empty, got %s", rec.ScrapeError)
	}

	if rec.LimitValue == nil {
		t.Fatal("LimitValue: expected 1000, got nil")
	}
	if *rec.LimitValue != 1000.0 {
		t.Errorf("LimitValue: expected 1000, got %f", *rec.LimitValue)
	}

	if rec.UsedValue == nil {
		t.Fatal("UsedValue: expected 500, got nil")
	}
	if *rec.UsedValue != 500.0 {
		t.Errorf("UsedValue: expected 500, got %f", *rec.UsedValue)
	}

	if rec.RemainingValue == nil {
		t.Fatal("RemainingValue: expected 500, got nil")
	}
	if *rec.RemainingValue != 500.0 {
		t.Errorf("RemainingValue: expected 500, got %f", *rec.RemainingValue)
	}
}

func TestKimiProviderHandlesUnlimited(t *testing.T) {
	respPayload := map[string]any{
		"data": map[string]any{
			"daily": map[string]any{
				"limit":     "unlimited",
				"usage":     10.0,
				"remaining": "unlimited",
			},
		},
	}
	payloadBytes, _ := json.Marshal(respPayload)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write(payloadBytes)
	}))
	defer srv.Close()

	cli := NewClient(srv.URL, "test-api-key", "test-account")
	records, err := cli.Fetch(context.Background())
	if err != nil {
		t.Fatalf("Fetch returned unexpected error: %v", err)
	}

	if len(records) != 1 {
		t.Fatalf("expected 1 record, got %d", len(records))
	}

	rec := records[0]
	if rec.Provider != "kimi" {
		t.Errorf("Provider: expected kimi, got %s", rec.Provider)
	}
	if rec.Window != "daily" {
		t.Errorf("Window: expected daily, got %s", rec.Window)
	}
	if !rec.Unlimited {
		t.Error("Unlimited: expected true, got false")
	}
	if rec.LimitValue != nil {
		t.Errorf("LimitValue: expected nil for unlimited, got %v", *rec.LimitValue)
	}
	if rec.RemainingValue != nil {
		t.Errorf("RemainingValue: expected nil for unlimited, got %v", *rec.RemainingValue)
	}
	if rec.UsedValue == nil {
		t.Fatal("UsedValue: expected 10 (numeric usage even with unlimited limit/remaining), got nil")
	}
	if *rec.UsedValue != 10.0 {
		t.Errorf("UsedValue: expected 10, got %f", *rec.UsedValue)
	}
	if rec.ScrapeSuccess != true {
		t.Error("ScrapeSuccess: expected true, got false")
	}
}

func TestKimiProviderHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	cli := NewClient(srv.URL, "test-api-key", "test-account")
	records, err := cli.Fetch(context.Background())
	if err != nil {
		t.Fatalf("Fetch should not return error directly, got: %v", err)
	}

	if len(records) != 1 {
		t.Fatalf("expected 1 error record, got %d", len(records))
	}

	rec := records[0]
	if rec.ScrapeSuccess {
		t.Error("ScrapeSuccess: expected false, got true")
	}
	if rec.ScrapeError == "" {
		t.Error("ScrapeError: expected non-empty error message")
	}
}

func TestKimiProviderSkipsUnknownWindows(t *testing.T) {
	respPayload := map[string]any{
		"data": map[string]any{
			"monthly": map[string]any{
				"limit":     1000.0,
				"usage":     500.0,
				"remaining": 500.0,
			},
			"unknown_window": map[string]any{
				"limit":     2000.0,
				"usage":     100.0,
				"remaining": 1900.0,
			},
		},
	}
	payloadBytes, _ := json.Marshal(respPayload)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write(payloadBytes)
	}))
	defer srv.Close()

	cli := NewClient(srv.URL, "test-api-key", "test-account")
	records, err := cli.Fetch(context.Background())
	if err != nil {
		t.Fatalf("Fetch returned unexpected error: %v", err)
	}

	if len(records) != 1 {
		t.Errorf("expected 1 record (monthly only), got %d", len(records))
	}
	if records[0].Window != "monthly" {
		t.Errorf("expected window=monthly, got %s", records[0].Window)
	}
}