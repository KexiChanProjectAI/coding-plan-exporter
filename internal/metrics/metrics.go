package metrics

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/kexi/coding-plan-exporter/internal/domain"
)

const namespace = "codingplan"

var (
	limitGauge = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Namespace: namespace,
		Name:      "limit",
		Help:      "Quota limit for the given provider, account, resource, and window.",
	}, []string{"provider", "account", "resource", "window"})

	usedGauge = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Namespace: namespace,
		Name:      "used",
		Help:      "Quota used for the given provider, account, resource, and window.",
	}, []string{"provider", "account", "resource", "window"})

	remainingGauge = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Namespace: namespace,
		Name:      "remaining",
		Help:      "Quota remaining for the given provider, account, resource, and window.",
	}, []string{"provider", "account", "resource", "window"})

	resetTimestampGauge = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Namespace: namespace,
		Name:      "reset_timestamp_seconds",
		Help:      "Unix timestamp when the quota window resets.",
	}, []string{"provider", "account", "resource", "window"})

	unlimitedGauge = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Namespace: namespace,
		Name:      "unlimited",
		Help:      "1 if the quota is unlimited, 0 otherwise.",
	}, []string{"provider", "account", "resource", "window"})

	scrapeSuccessGauge = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Namespace: namespace,
		Name:      "scrape_success",
		Help:      "1 if the last scrape succeeded, 0 otherwise.",
	}, []string{"provider", "account"})

	scrapeTimestampGauge = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Namespace: namespace,
		Name:      "scrape_timestamp_seconds",
		Help:      "Unix timestamp of the last scrape attempt.",
	}, []string{"provider", "account"})

	dataAgeGauge = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Namespace: namespace,
		Name:      "data_age_seconds",
		Help:      "Seconds since the last successful scrape.",
	}, []string{"provider", "account"})

	httpRequestDuration = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Namespace: namespace,
		Name:      "http_request_duration_seconds",
		Help:      "Duration of the last HTTP request to the provider.",
	}, []string{"provider", "account"})

	lastPollDuration = prometheus.NewGauge(prometheus.GaugeOpts{
		Namespace: namespace,
		Name:      "last_poll_duration_seconds",
		Help:      "Duration of the last poll cycle across all accounts.",
	})

	configValid = prometheus.NewGauge(prometheus.GaugeOpts{
		Namespace: namespace,
		Name:      "config_valid",
		Help:      "1 if the configuration is valid.",
	})

	buildInfo = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Namespace: namespace,
		Name:      "build_info",
		Help:      "Build information about the exporter.",
	}, []string{"version", "commit", "date"})
)

func init() {
	prometheus.MustRegister(
		limitGauge,
		usedGauge,
		remainingGauge,
		resetTimestampGauge,
		unlimitedGauge,
		scrapeSuccessGauge,
		scrapeTimestampGauge,
		dataAgeGauge,
		httpRequestDuration,
		lastPollDuration,
		configValid,
		buildInfo,
	)
}

// Update populates Prometheus gauges from a snapshot of normalized records.
// lastSuccessTimes maps account name to the Unix timestamp of the last successful scrape.
func Update(snapshot map[string][]domain.NormalizedQuotaRecord, lastSuccessTimes map[string]float64) {
	now := float64(time.Now().Unix())

	for account, records := range snapshot {
		lastSuccess := lastSuccessTimes[account]

		for _, rec := range records {
			labels := prometheus.Labels{
				"provider": rec.Provider,
				"account":  account,
				"resource": rec.Resource,
				"window":   rec.Window,
			}

			if rec.Unlimited {
				unlimitedGauge.With(labels).Set(1)
				limitGauge.Delete(labels)
				remainingGauge.Delete(labels)
			} else {
				unlimitedGauge.With(labels).Set(0)
				if rec.LimitValue != nil {
					limitGauge.With(labels).Set(*rec.LimitValue)
				} else {
					limitGauge.Delete(labels)
				}
				if rec.RemainingValue != nil {
					remainingGauge.With(labels).Set(*rec.RemainingValue)
				} else {
					remainingGauge.Delete(labels)
				}
			}

			if rec.UsedValue != nil {
				usedGauge.With(labels).Set(*rec.UsedValue)
			} else {
				usedGauge.Delete(labels)
			}

			if rec.ResetTimestampS != nil {
				resetTimestampGauge.With(labels).Set(*rec.ResetTimestampS)
			} else {
				resetTimestampGauge.Delete(labels)
			}

			scrapeLabels := prometheus.Labels{
				"provider": rec.Provider,
				"account":  account,
			}
			if rec.ScrapeSuccess {
				scrapeSuccessGauge.With(scrapeLabels).Set(1)
				dataAgeGauge.With(scrapeLabels).Set(0)
			} else {
				scrapeSuccessGauge.With(scrapeLabels).Set(0)
				if lastSuccess > 0 {
					dataAgeGauge.With(scrapeLabels).Set(now - lastSuccess)
				} else {
					dataAgeGauge.With(scrapeLabels).Set(now)
				}
			}
			scrapeTimestampGauge.With(scrapeLabels).Set(rec.ScrapedAtUnixS)
		}
	}
}

func ResetAll() {
	limitGauge.Reset()
	usedGauge.Reset()
	remainingGauge.Reset()
	resetTimestampGauge.Reset()
	unlimitedGauge.Reset()
	scrapeSuccessGauge.Reset()
	scrapeTimestampGauge.Reset()
	dataAgeGauge.Reset()
	httpRequestDuration.Reset()
	lastPollDuration.Set(0)
	configValid.Set(0)
	buildInfo.Reset()
}

// SetConfigValid sets the config_valid gauge.
func SetConfigValid(valid bool) {
	if valid {
		configValid.Set(1)
	} else {
		configValid.Set(0)
	}
}

// SetBuildInfo sets the build_info gauge.
func SetBuildInfo(version, commit, date string) {
	buildInfo.With(prometheus.Labels{
		"version": version,
		"commit":  commit,
		"date":    date,
	}).Set(1)
}

// SetLastPollDuration sets the last_poll_duration_seconds gauge.
func SetLastPollDuration(d time.Duration) {
	lastPollDuration.Set(d.Seconds())
}

// SetHTTPRequestDuration sets the http_request_duration_seconds gauge.
func SetHTTPRequestDuration(provider, account string, d time.Duration) {
	httpRequestDuration.With(prometheus.Labels{
		"provider": provider,
		"account":  account,
	}).Set(d.Seconds())
}

// ClearAccountMetrics removes all metrics for a given account.
func ClearAccountMetrics(account string) {
	for _, rec := range []struct{ resource, window string }{
		{"requests", "monthly"},
		{"requests", "daily"},
		{"requests", "rolling_5h"},
		{"requests", "rolling_7d"},
		{"requests", "concurrent"},
		{"tokens", "monthly"},
		{"tokens", "daily"},
		{"tokens", "rolling_5h"},
		{"tokens", "rolling_7d"},
		{"tokens", "concurrent"},
		{"tool_calls", "monthly"},
		{"tool_calls", "daily"},
		{"tool_calls", "rolling_5h"},
		{"tool_calls", "rolling_7d"},
		{"tool_calls", "concurrent"},
		{"parallel_requests", "monthly"},
		{"parallel_requests", "daily"},
		{"parallel_requests", "rolling_5h"},
		{"parallel_requests", "rolling_7d"},
		{"parallel_requests", "concurrent"},
	} {
		labels := prometheus.Labels{
			"provider": "",
			"account":  account,
			"resource": rec.resource,
			"window":   rec.window,
		}
		limitGauge.Delete(labels)
		usedGauge.Delete(labels)
		remainingGauge.Delete(labels)
		resetTimestampGauge.Delete(labels)
		unlimitedGauge.Delete(labels)
	}
}

// SnapshotGetter is the interface the poller satisfies for metrics updates.
type SnapshotGetter interface {
	GetSnapshot() map[string][]domain.NormalizedQuotaRecord
	GetLastSuccessTimes() map[string]float64
}

// Collector implements prometheus.Collector to serve metrics from the poller cache.
type Collector struct {
	getter SnapshotGetter
}

// NewCollector creates a new Collector backed by the given snapshot getter.
func NewCollector(getter SnapshotGetter) *Collector {
	return &Collector{getter: getter}
}

// Describe implements prometheus.Collector.
func (c *Collector) Describe(ch chan<- *prometheus.Desc) {
	// Send at least one descriptor to satisfy the interface
	ch <- limitGauge.WithLabelValues("", "", "", "").Desc()
}

// Collect implements prometheus.Collector.
func (c *Collector) Collect(ch chan<- prometheus.Metric) {
	snapshot := c.getter.GetSnapshot()
	lastSuccessTimes := c.getter.GetLastSuccessTimes()
	Update(snapshot, lastSuccessTimes)

	// Collect all registered metrics
	for _, m := range []prometheus.Collector{
		limitGauge,
		usedGauge,
		remainingGauge,
		resetTimestampGauge,
		unlimitedGauge,
		scrapeSuccessGauge,
		scrapeTimestampGauge,
		dataAgeGauge,
		httpRequestDuration,
		lastPollDuration,
		configValid,
		buildInfo,
	} {
		m.Collect(ch)
	}
}
