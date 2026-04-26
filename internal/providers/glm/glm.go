// Package glm provides the GLM/Z.ai provider client.
package glm

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/kexi/coding-plan-exporter/internal/domain"
)

// Client is a GLM/Z.ai API client for fetching quota usage.
type Client struct {
	baseURL string
	apiKey  string
	account string
	httpCli *http.Client
}

// NewClient creates a new GLM provider client.
func NewClient(baseURL, apiKey, account string) *Client {
	return &Client{
		baseURL: baseURL,
		apiKey:  apiKey,
		account: account,
		httpCli: &http.Client{Timeout: 10 * time.Second},
	}
}

// glmResponse represents the GLM API response structure.
type glmResponse struct {
	Data struct {
		Limits []glmLimit `json:"limits"`
	} `json:"data"`
}

// glmLimit represents a single limit entry in the GLM response.
type glmLimit struct {
	Unit      int     `json:"unit"`
	Total     float64 `json:"total"`
	Used      float64 `json:"used"`
	Remaining float64 `json:"remaining"`
	Type      string  `json:"type"`
}

// unitCodeToWindow maps GLM unit codes to normalized window names.
var unitCodeToWindow = map[int]string{
	3: "rolling_5h",
	5: "monthly",
	6: "rolling_7d",
}

// Fetch retrieves the current quota usage from GLM API and normalizes it.
func (c *Client) Fetch(ctx context.Context) ([]domain.NormalizedQuotaRecord, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/api/monitor/usage/quota/limit", nil)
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

	var glmResp glmResponse
	if err := json.NewDecoder(resp.Body).Decode(&glmResp); err != nil {
		return c.errorRecord(fmt.Errorf("parsing response: %w", err)), nil
	}

	return c.normalize(glmResp), nil
}

// normalize maps GLM response limits to normalized records.
func (c *Client) normalize(resp glmResponse) []domain.NormalizedQuotaRecord {
	var records []domain.NormalizedQuotaRecord
	now := float64(time.Now().Unix())

	for _, limit := range resp.Data.Limits {
		window, ok := unitCodeToWindow[limit.Unit]
		if !ok {
			// Unknown unit code: skip the entry, do not panic
			continue
		}

		rec := domain.NormalizedQuotaRecord{
			Provider:        "glm",
			Account:         c.account,
			Resource:        limit.Type,
			Window:          window,
			LimitValue:      &limit.Total,
			UsedValue:       &limit.Used,
			RemainingValue:  &limit.Remaining,
			Unlimited:       false,
			ScrapeSuccess:   true,
			ScrapedAtUnixS:  now,
		}
		records = append(records, rec)
	}

	return records
}

// errorRecord creates a single error record with ScrapeSuccess=false.
func (c *Client) errorRecord(err error) []domain.NormalizedQuotaRecord {
	return []domain.NormalizedQuotaRecord{
		{
			Provider:       "glm",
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