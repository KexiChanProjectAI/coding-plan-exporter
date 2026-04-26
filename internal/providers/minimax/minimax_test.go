package minimax

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMiniMaxProviderNormalizesNativeWeeklyQuota(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "GET", r.Method)
		assert.Equal(t, "Bearer test-api-key", r.Header.Get("Authorization"))
		assert.Equal(t, "/v1/api/openplatform/coding_plan/remains", r.URL.Path)

		resp := map[string]any{
			"data": map[string]any{
				"model_remains": []map[string]any{
					{
						"model_id":                    "test-model",
						"current_interval_total_count": 100,
						"current_interval_remain_count": 80,
						"current_interval_reset_time":   1715000000,
						"weekly_total_count":           1000,
						"weekly_remain_count":          900,
					},
				},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	client := NewClient(server.URL, "test-api-key", "test-account")
	records, err := client.Fetch(context.Background())
	require.NoError(t, err)
	require.Len(t, records, 2)

	intervalRec := records[0]
	assert.Equal(t, "minimax", intervalRec.Provider)
	assert.Equal(t, "test-account", intervalRec.Account)
	assert.Equal(t, "requests", intervalRec.Resource)
	assert.Equal(t, "rolling_5h", intervalRec.Window)
	assert.Equal(t, float64(100), *intervalRec.LimitValue)
	assert.Equal(t, float64(20), *intervalRec.UsedValue)
	assert.Equal(t, float64(80), *intervalRec.RemainingValue)
	assert.Equal(t, float64(1715000000), *intervalRec.ResetTimestampS)
	assert.True(t, intervalRec.ScrapeSuccess)
	assert.Empty(t, intervalRec.ScrapeError)

	weeklyRec := records[1]
	assert.Equal(t, "rolling_7d", weeklyRec.Window)
	assert.Equal(t, float64(1000), *weeklyRec.LimitValue)
	assert.Equal(t, float64(100), *weeklyRec.UsedValue)
	assert.Equal(t, float64(900), *weeklyRec.RemainingValue)
	assert.True(t, weeklyRec.ScrapeSuccess)
}

func TestMiniMaxProviderSynthesizesWeeklyQuota(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := map[string]any{
			"data": map[string]any{
				"model_remains": []map[string]any{
					{
						"model_id":                    "synth-model",
						"current_interval_total_count": 50,
						"current_interval_remain_count": 30,
						"current_interval_reset_time":   1715000000,
					},
				},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	client := NewClient(server.URL, "test-api-key", "synth-account")
	records, err := client.Fetch(context.Background())
	require.NoError(t, err)
	require.Len(t, records, 2)

	intervalRec := records[0]
	assert.Equal(t, "rolling_5h", intervalRec.Window)
	assert.Equal(t, float64(50), *intervalRec.LimitValue)
	assert.Equal(t, float64(20), *intervalRec.UsedValue)
	assert.Equal(t, float64(30), *intervalRec.RemainingValue)

	weeklyRec := records[1]
	assert.Equal(t, "rolling_7d", weeklyRec.Window)
	assert.Equal(t, float64(500), *weeklyRec.LimitValue)
	assert.Equal(t, float64(0), *weeklyRec.UsedValue)
	assert.Equal(t, float64(500), *weeklyRec.RemainingValue)
	assert.True(t, weeklyRec.ScrapeSuccess)
}

func TestMiniMaxProviderHTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	client := NewClient(server.URL, "test-api-key", "err-account")
	records, err := client.Fetch(context.Background())
	require.NoError(t, err)
	require.Len(t, records, 1)
	assert.False(t, records[0].ScrapeSuccess)
	assert.Contains(t, records[0].ScrapeError, "unexpected status 500")
}

func TestMiniMaxProviderParseError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte("not json"))
	}))
	defer server.Close()

	client := NewClient(server.URL, "test-api-key", "parse-account")
	records, err := client.Fetch(context.Background())
	require.NoError(t, err)
	require.Len(t, records, 1)
	assert.False(t, records[0].ScrapeSuccess)
	assert.Contains(t, records[0].ScrapeError, "decoding response")
}

func TestMiniMaxProviderNoModels(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := map[string]any{
			"data": map[string]any{
				"model_remains": []map[string]any{},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	client := NewClient(server.URL, "test-api-key", "empty-account")
	records, err := client.Fetch(context.Background())
	require.NoError(t, err)
	assert.Len(t, records, 0)
}

func TestMiniMaxProviderZeroWeeklyFields(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := map[string]any{
			"data": map[string]any{
				"model_remains": []map[string]any{
					{
						"model_id":                    "zero-weekly-model",
						"current_interval_total_count": 200,
						"current_interval_remain_count": 100,
						"current_interval_reset_time":   float64(time.Now().Unix()),
						"weekly_total_count":           0,
						"weekly_remain_count":          0,
					},
				},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	client := NewClient(server.URL, "test-api-key", "zero-weekly-account")
	records, err := client.Fetch(context.Background())
	require.NoError(t, err)
	require.Len(t, records, 2)

	intervalRec := records[0]
	assert.Equal(t, float64(200), *intervalRec.LimitValue)
	assert.Equal(t, float64(100), *intervalRec.UsedValue)

	weeklyRec := records[1]
	assert.Equal(t, float64(2000), *weeklyRec.LimitValue)
	assert.Equal(t, float64(0), *weeklyRec.UsedValue)
	assert.Equal(t, float64(2000), *weeklyRec.RemainingValue)
}