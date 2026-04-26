// Package domain provides the normalized quota record types shared across providers.
package domain

// NormalizedQuotaRecord represents a single normalized quota measurement.
type NormalizedQuotaRecord struct {
	Provider          string   // minimax | glm | kimi
	Account           string   // from config only
	Resource          string   // requests | tokens | tool_calls | parallel_requests
	Window            string   // rolling_5h | rolling_7d | daily | monthly | concurrent
	LimitValue        *float64 // nil when unlimited/non-numeric
	UsedValue         *float64 // nil when not derivable
	RemainingValue    *float64 // nil when unlimited/non-numeric
	ResetTimestampS   *float64 // nil when absent/non-applicable
	Unlimited         bool
	ScrapeSuccess     bool
	ScrapeError       string   // internal only, never a metric label
	ScrapedAtUnixS    float64
}