package minimax

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/kexi/coding-plan-exporter/internal/domain"
)

// Client interacts with the MiniMax coding plan API.
type Client struct {
	baseURL   string
	apiKey    string
	account   string
	httpClient *http.Client
}

// NewClient creates a new MiniMax API client.
func NewClient(baseURL, apiKey, account string) *Client {
	return &Client{
		baseURL: baseURL,
		apiKey:  apiKey,
		account: account,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

type apiResponse struct {
	Data struct {
		ModelRemains []modelRemain `json:"model_remains"`
	} `json:"data"`
}

type modelRemain struct {
	ModelID                    string  `json:"model_id"`
	CurrentIntervalTotalCount  float64 `json:"current_interval_total_count"`
	CurrentIntervalRemainCount float64 `json:"current_interval_remain_count"`
	CurrentIntervalResetTime   float64 `json:"current_interval_reset_time"`
	WeeklyTotalCount           float64 `json:"weekly_total_count"`
	WeeklyRemainCount          float64 `json:"weekly_remain_count"`
}

// Fetch queries the MiniMax API and returns normalized quota records.
func (c *Client) Fetch(ctx context.Context) ([]domain.NormalizedQuotaRecord, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/v1/api/openplatform/coding_plan/remains", nil)
	if err != nil {
		return c.errorRecord(fmt.Errorf("creating request: %w", err)), nil
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return c.errorRecord(fmt.Errorf("executing request: %w", err)), nil
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return c.errorRecord(fmt.Errorf("unexpected status %d", resp.StatusCode)), nil
	}

	var ar apiResponse
	if err := json.NewDecoder(resp.Body).Decode(&ar); err != nil {
		return c.errorRecord(fmt.Errorf("decoding response: %w", err)), nil
	}

	now := float64(time.Now().Unix())
	var records []domain.NormalizedQuotaRecord

	for _, m := range ar.Data.ModelRemains {
		// 5-hour rolling window record
		used5h := m.CurrentIntervalTotalCount - m.CurrentIntervalRemainCount
		records = append(records, domain.NormalizedQuotaRecord{
			Provider:        "minimax",
			Account:        c.account,
			Resource:       "requests",
			Window:         "rolling_5h",
			LimitValue:     &m.CurrentIntervalTotalCount,
			UsedValue:      &used5h,
			RemainingValue: &m.CurrentIntervalRemainCount,
			ResetTimestampS: &m.CurrentIntervalResetTime,
			ScrapeSuccess:  true,
			ScrapedAtUnixS: now,
		})

		// Weekly record: use native if present and > 0, otherwise synthesize
		if m.WeeklyTotalCount > 0 && m.WeeklyRemainCount > 0 {
			weeklyUsed := m.WeeklyTotalCount - m.WeeklyRemainCount
			records = append(records, domain.NormalizedQuotaRecord{
				Provider:        "minimax",
				Account:        c.account,
				Resource:       "requests",
				Window:         "rolling_7d",
				LimitValue:     &m.WeeklyTotalCount,
				UsedValue:      &weeklyUsed,
				RemainingValue: &m.WeeklyRemainCount,
				ScrapeSuccess:  true,
				ScrapedAtUnixS: now,
			})
		} else {
			// Synthesize: 10 × interval limit, used = 0
			synthLimit := 10 * m.CurrentIntervalTotalCount
			synthRemaining := synthLimit
			synthUsed := 0.0
			records = append(records, domain.NormalizedQuotaRecord{
				Provider:        "minimax",
				Account:        c.account,
				Resource:       "requests",
				Window:         "rolling_7d",
				LimitValue:     &synthLimit,
				UsedValue:      &synthUsed,
				RemainingValue: &synthRemaining,
				ScrapeSuccess:  true,
				ScrapedAtUnixS: now,
			})
		}
	}

	return records, nil
}

func (c *Client) errorRecord(err error) []domain.NormalizedQuotaRecord {
	return []domain.NormalizedQuotaRecord{
		{
			Provider:       "minimax",
			Account:        c.account,
			ScrapeSuccess:  false,
			ScrapeError:    err.Error(),
			ScrapedAtUnixS: float64(time.Now().Unix()),
		},
	}
}