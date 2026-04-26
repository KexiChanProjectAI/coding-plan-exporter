package metrics

import (
	"testing"

	"github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/kexi/coding-plan-exporter/internal/domain"
)

func float64Ptr(v float64) *float64 {
	return &v
}

func TestUpdateSetsGauges(t *testing.T) {
	snapshot := map[string][]domain.NormalizedQuotaRecord{
		"account1": {
			{
				Provider:        "kimi",
				Account:         "account1",
				Resource:        "requests",
				Window:          "daily",
				LimitValue:      float64Ptr(100),
				UsedValue:       float64Ptr(50),
				RemainingValue:  float64Ptr(50),
				ResetTimestampS: float64Ptr(1700000000),
				Unlimited:       false,
				ScrapeSuccess:   true,
				ScrapeError:     "",
				ScrapedAtUnixS:  1700000100,
			},
		},
	}

	lastSuccessTimes := map[string]float64{
		"account1": 1700000100,
	}
	Update(snapshot, lastSuccessTimes)

	if v := testutil.ToFloat64(limitGauge.WithLabelValues("kimi", "account1", "requests", "daily")); v != 100 {
		t.Errorf("expected limit=100, got %v", v)
	}
	if v := testutil.ToFloat64(usedGauge.WithLabelValues("kimi", "account1", "requests", "daily")); v != 50 {
		t.Errorf("expected used=50, got %v", v)
	}
	if v := testutil.ToFloat64(remainingGauge.WithLabelValues("kimi", "account1", "requests", "daily")); v != 50 {
		t.Errorf("expected remaining=50, got %v", v)
	}
	if v := testutil.ToFloat64(resetTimestampGauge.WithLabelValues("kimi", "account1", "requests", "daily")); v != 1700000000 {
		t.Errorf("expected reset=1700000000, got %v", v)
	}
	if v := testutil.ToFloat64(unlimitedGauge.WithLabelValues("kimi", "account1", "requests", "daily")); v != 0 {
		t.Errorf("expected unlimited=0, got %v", v)
	}
	if v := testutil.ToFloat64(scrapeSuccessGauge.WithLabelValues("kimi", "account1")); v != 1 {
		t.Errorf("expected scrape_success=1, got %v", v)
	}
}

func TestUnlimitedOmitsLimitRemaining(t *testing.T) {
	snapshot := map[string][]domain.NormalizedQuotaRecord{
		"unlimited-account": {
			{
				Provider:        "glm",
				Account:         "unlimited-account",
				Resource:        "tokens",
				Window:          "monthly",
				LimitValue:      nil,
				UsedValue:       nil,
				RemainingValue:  nil,
				ResetTimestampS: nil,
				Unlimited:       true,
				ScrapeSuccess:   true,
				ScrapeError:     "",
				ScrapedAtUnixS:  1700000100,
			},
		},
	}

	lastSuccessTimes := map[string]float64{
		"unlimited-account": 1700000100,
	}
	Update(snapshot, lastSuccessTimes)

	if v := testutil.ToFloat64(unlimitedGauge.WithLabelValues("glm", "unlimited-account", "tokens", "monthly")); v != 1 {
		t.Errorf("expected unlimited=1, got %v", v)
	}
}
