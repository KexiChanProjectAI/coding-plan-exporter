// Package kimi provides the Kimi provider client.
package kimi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/kexi/coding-plan-exporter/internal/domain"
)

// Client is a Kimi API client for fetching quota usage.
type Client struct {
	baseURL string
	apiKey  string
	account string
	httpCli *http.Client
}

// NewClient creates a new Kimi provider client.
func NewClient(baseURL, apiKey, account string) *Client {
	return &Client{
		baseURL: baseURL,
		apiKey:  apiKey,
		account: account,
		httpCli: &http.Client{Timeout: 10 * time.Second},
	}
}

// kimiResponse represents the Kimi API response structure.
type kimiResponse struct {
	Data struct {
		Monthly  *kimiWindow `json:"monthly"`
		Daily    *kimiWindow `json:"daily"`
		Rolling5H *kimiWindow `json:"rolling_5h"`
		Rolling7D *kimiWindow `json:"rolling_7d"`
		Concurrent *kimiWindow `json:"concurrent"`
	} `json:"data"`
}

// kimiWindow represents a single quota window with optional numeric or "unlimited" values.
type kimiWindow struct {
	Limit     any `json:"limit"`
	Usage     any `json:"usage"`
	Remaining any `json:"remaining"`
}

// Fetch retrieves the current quota usage from Kimi API and normalizes it.
func (c *Client) Fetch(ctx context.Context) ([]domain.NormalizedQuotaRecord, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/coding/v1/usages", nil)
	if err != nil {
		return c.errorRecord(fmt.Errorf("creating request: %w", err)), nil
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)

	resp, err := c.httpCli.Do(req)
	if err != nil {
		return c.errorRecord(fmt.Errorf("request failed: %w", err)), nil
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return c.errorRecord(fmt.Errorf("unexpected status %d", resp.StatusCode)), nil
	}

	var kimiResp kimiResponse
	if err := json.NewDecoder(resp.Body).Decode(&kimiResp); err != nil {
		return c.errorRecord(fmt.Errorf("parsing response: %w", err)), nil
	}

	return c.normalize(kimiResp), nil
}

// normalize maps Kimi response windows to normalized records.
func (c *Client) normalize(resp kimiResponse) []domain.NormalizedQuotaRecord {
	var records []domain.NormalizedQuotaRecord
	now := float64(time.Now().Unix())

	// Map of window name -> kimiWindow pointer
	windows := map[string]**kimiWindow{
		"monthly":     &resp.Data.Monthly,
		"daily":       &resp.Data.Daily,
		"rolling_5h":  &resp.Data.Rolling5H,
		"rolling_7d":  &resp.Data.Rolling7D,
		"concurrent":  &resp.Data.Concurrent,
	}

	for name, winPtr := range windows {
		if *winPtr == nil {
			continue
		}
		rec := c.mapWindow(name, *winPtr, now)
		records = append(records, rec)
	}

	return records
}

// mapWindow converts a single kimiWindow into a NormalizedQuotaRecord.
func (c *Client) mapWindow(name string, win *kimiWindow, now float64) domain.NormalizedQuotaRecord {
	rec := domain.NormalizedQuotaRecord{
		Provider:       "kimi",
		Account:        c.account,
		Resource:       "requests",
		Window:         name,
		Unlimited:      false,
		ScrapeSuccess:  true,
		ScrapedAtUnixS: now,
	}

	limit, limitUnlimited := parseNumericOrUnlimited(win.Limit)
	used, _ := parseNumericOrUnlimited(win.Usage)
	remaining, remainingUnlimited := parseNumericOrUnlimited(win.Remaining)

	if limitUnlimited || remainingUnlimited {
		rec.Unlimited = true
		rec.LimitValue = nil
		rec.RemainingValue = nil
	} else {
		rec.LimitValue = limit
		rec.RemainingValue = remaining
	}

	rec.UsedValue = used

	return rec
}

// parseNumericOrUnlimited extracts a float64 pointer from numeric or "unlimited" values.
// Returns (value, isNil) where isNil indicates the value should be treated as absent.
func parseNumericOrUnlimited(v any) (*float64, bool) {
	if v == nil {
		return nil, true
	}
	switch val := v.(type) {
	case float64:
		return &val, false
	case int:
		f := float64(val)
		return &f, false
	case int64:
		f := float64(val)
		return &f, false
	case string:
		if val == "unlimited" {
			return nil, true
		}
		return nil, true
	default:
		return nil, true
	}
}

// errorRecord creates a single error record with ScrapeSuccess=false.
func (c *Client) errorRecord(err error) []domain.NormalizedQuotaRecord {
	return []domain.NormalizedQuotaRecord{
		{
			Provider:       "kimi",
			Account:        c.account,
			Resource:       "requests",
			Window:         "monthly", // dummy window for error case
			Unlimited:      false,
			ScrapeSuccess:  false,
			ScrapeError:    err.Error(),
			ScrapedAtUnixS: float64(time.Now().Unix()),
		},
	}
}