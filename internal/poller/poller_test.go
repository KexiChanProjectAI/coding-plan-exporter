package poller

import (
	"context"
	"testing"
	"time"

	"github.com/kexi/coding-plan-exporter/internal/config"
	"github.com/kexi/coding-plan-exporter/internal/domain"
)

type stubClient struct {
	records []domain.NormalizedQuotaRecord
	fail    bool
}

func (s *stubClient) Fetch(ctx context.Context) ([]domain.NormalizedQuotaRecord, error) {
	if s.fail {
		return []domain.NormalizedQuotaRecord{
			{
				Provider:      "stub",
				Account:       "stub-account",
				ScrapeSuccess: false,
				ScrapeError:   "stub failure",
			},
		}, nil
	}
	return s.records, nil
}

func TestPollerPerformsInitialFetch(t *testing.T) {
	cfg := &config.Config{
		ListenAddress:       ":9108",
		PollIntervalSeconds: 15,
		MetricsBasicAuth: config.BasicAuthConfig{
			Username: "u",
			Password: "p",
		},
		Accounts: []config.AccountConfig{
			{Name: "acc1", Provider: "kimi", APIKey: "key1", BaseURL: "http://localhost:1"},
		},
	}

	p := New(cfg)
	if len(p.accounts) != 1 {
		t.Fatalf("expected 1 account, got %d", len(p.accounts))
	}

	p.accounts[0].Client = &stubClient{
		records: []domain.NormalizedQuotaRecord{
			{Provider: "kimi", Account: "acc1", Resource: "requests", Window: "monthly", ScrapeSuccess: true},
		},
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	p.Start(ctx)
	defer p.Stop()

	time.Sleep(100 * time.Millisecond)

	snap := p.GetSnapshot()
	if len(snap) != 1 {
		t.Fatalf("expected 1 account in snapshot, got %d", len(snap))
	}
	recs, ok := snap["acc1"]
	if !ok {
		t.Fatalf("expected acc1 in snapshot")
	}
	if len(recs) != 1 {
		t.Fatalf("expected 1 record, got %d", len(recs))
	}
	if !recs[0].ScrapeSuccess {
		t.Fatalf("expected scrape success")
	}
}

func TestPollerIsolatesProviderFailure(t *testing.T) {
	cfg := &config.Config{
		ListenAddress:       ":9108",
		PollIntervalSeconds: 15,
		MetricsBasicAuth: config.BasicAuthConfig{
			Username: "u",
			Password: "p",
		},
		Accounts: []config.AccountConfig{
			{Name: "good", Provider: "kimi", APIKey: "key1", BaseURL: "http://localhost:1"},
			{Name: "bad", Provider: "glm", APIKey: "key2", BaseURL: "http://localhost:2"},
		},
	}

	p := New(cfg)
	if len(p.accounts) != 2 {
		t.Fatalf("expected 2 accounts, got %d", len(p.accounts))
	}

	p.accounts[0].Client = &stubClient{
		records: []domain.NormalizedQuotaRecord{
			{Provider: "kimi", Account: "good", Resource: "requests", Window: "monthly", ScrapeSuccess: true},
		},
	}
	p.accounts[1].Client = &stubClient{fail: true}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	p.Start(ctx)
	defer p.Stop()

	time.Sleep(100 * time.Millisecond)

	snap := p.GetSnapshot()
	if len(snap) != 2 {
		t.Fatalf("expected 2 accounts in snapshot, got %d", len(snap))
	}

	goodRecs, ok := snap["good"]
	if !ok {
		t.Fatalf("expected good account in snapshot")
	}
	if len(goodRecs) != 1 || !goodRecs[0].ScrapeSuccess {
		t.Fatalf("expected good account to have successful scrape")
	}

	badRecs, ok := snap["bad"]
	if !ok {
		t.Fatalf("expected bad account in snapshot")
	}
	if len(badRecs) != 1 || badRecs[0].ScrapeSuccess {
		t.Fatalf("expected bad account to have failed scrape")
	}
}

func TestPollerStaleDataOnFailure(t *testing.T) {
	cfg := &config.Config{
		ListenAddress:       ":9108",
		PollIntervalSeconds: 15,
		MetricsBasicAuth: config.BasicAuthConfig{
			Username: "u",
			Password: "p",
		},
		Accounts: []config.AccountConfig{
			{Name: "acc1", Provider: "kimi", APIKey: "key1", BaseURL: "http://localhost:1"},
		},
	}

	p := New(cfg)
	stub := &stubClient{
		records: []domain.NormalizedQuotaRecord{
			{Provider: "kimi", Account: "acc1", Resource: "requests", Window: "monthly", ScrapeSuccess: true},
		},
	}
	p.accounts[0].Client = stub

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	p.Start(ctx)
	defer p.Stop()

	time.Sleep(100 * time.Millisecond)

	snap := p.GetSnapshot()
	if !snap["acc1"][0].ScrapeSuccess {
		t.Fatalf("expected initial success")
	}

	stub.fail = true
	p.poll(ctx)

	snap = p.GetSnapshot()
	recs := snap["acc1"]
	if len(recs) != 1 {
		t.Fatalf("expected 1 record, got %d", len(recs))
	}
	if recs[0].ScrapeSuccess {
		t.Fatalf("expected scrape to be marked as failed after provider failure")
	}
	if recs[0].Resource != "requests" {
		t.Fatalf("expected stale data to preserve resource field, got %s", recs[0].Resource)
	}
}

func TestPollerDeepCopySnapshot(t *testing.T) {
	cfg := &config.Config{
		ListenAddress:       ":9108",
		PollIntervalSeconds: 15,
		MetricsBasicAuth: config.BasicAuthConfig{
			Username: "u",
			Password: "p",
		},
		Accounts: []config.AccountConfig{
			{Name: "acc1", Provider: "kimi", APIKey: "key1", BaseURL: "http://localhost:1"},
		},
	}

	p := New(cfg)
	p.accounts[0].Client = &stubClient{
		records: []domain.NormalizedQuotaRecord{
			{Provider: "kimi", Account: "acc1", Resource: "requests", Window: "monthly", ScrapeSuccess: true},
		},
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	p.Start(ctx)
	defer p.Stop()

	time.Sleep(100 * time.Millisecond)

	snap1 := p.GetSnapshot()
	snap2 := p.GetSnapshot()

	snap1["acc1"][0].Resource = "tokens"

	if snap2["acc1"][0].Resource != "requests" {
		t.Fatalf("expected deep copy: snap2 should not be affected by snap1 mutation")
	}
}
