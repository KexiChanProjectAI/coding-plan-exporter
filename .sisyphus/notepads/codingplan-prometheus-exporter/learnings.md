# Learnings — codingplan-prometheus-exporter

## Config Schema Implementation (Task 2)

### Pattern: Strict Validation with Meaningful Errors
- All validation rules from the plan are enforced in `validate()` with specific error messages
- No silent coercion except for documented `base_url` defaults
- Error messages include both the field name and the invalid value for easy debugging

### Default Base URLs
- Default base URLs applied via `applyDefaults()` AFTER JSON unmarshal but BEFORE validation
- Only applied when `base_url` is empty string (omitted from JSON)
- Defaults: kimi→`https://api.kimi.com`, glm→`https://api.z.ai`, minimax→`https://www.minimax.com`

### Validation Rules Implemented
- `listen_address` non-empty
- `poll_interval_seconds` must equal exactly 15
- `metrics_basic_auth.username` and `.password` both non-empty
- `accounts` at least one element
- `accounts[].name` unique and non-empty
- `accounts[].provider` one of: kimi, glm, minimax

### NormalizedQuotaRecord (domain.go)
- Already correctly defined in the stub with all fields from the plan contract
- Uses pointer types (*float64) for limit/used/remaining/reset_timestamp to allow nil (unlimited/non-numeric)
- bool for unlimited, scrape_success; string for scrape_error

## MiniMax Client Implementation (Task 5)

### API Details
- Endpoint: `GET {base_url}/v1/api/openplatform/coding_plan/remains`
- Auth: `Authorization: Bearer <api_key>` header
- Timeout: 10 seconds
- Response: JSON with `data.model_remains[]` array

### Response Shape (MiniMax)
```json
{
  "data": {
    "model_remains": [{
      "model_id": "...",
      "current_interval_total_count": 100,
      "current_interval_remain_count": 80,
      "current_interval_reset_time": 1715000000,
      "weekly_total_count": 1000,
      "weekly_remain_count": 900
    }]
  }
}
```

### Quota Normalization Rules
- 5h record: Window="rolling_5h", Resource="requests", Limit=interval_total, Used=total-remaining, Remaining=interval_remain, Reset=interval_reset_time
- Weekly (native): if weekly_total_count > 0 AND weekly_remain_count > 0, create weekly record with those values and Used=total-remain
- Weekly (synthetic): if weekly fields absent/zero, limit=10×interval_limit, remaining=10×interval_limit, used=0
- Both records get Provider="minimax", Account from config, ScrapeSuccess=true, ScrapedAtUnixS=now
- On error: single record with ScrapeSuccess=false, ScrapeError=message

### Client Struct
```go
type Client struct {
    baseURL    string
    apiKey     string
    account    string
    httpClient *http.Client
}
```
- Uses `net/http` with 10s timeout
- `Fetch(ctx) ([]NormalizedQuotaRecord, error)` — error only on network/timeout, HTTP errors are captured in record

### Test Coverage
- `TestMiniMaxProviderNormalizesNativeWeeklyQuota` — httptest with interval + weekly fields
- `TestMiniMaxProviderSynthesizesWeeklyQuota` — httptest with no weekly fields
- `TestMiniMaxProviderHTTPError` — 500 status
- `TestMiniMaxProviderParseError` — malformed JSON
- `TestMiniMaxProviderNoModels` — empty model_remains
- `TestMiniMaxProviderZeroWeeklyFields` — explicit zero weekly fields (treated as no weekly)

## GLM Provider Implementation (Task 4)

### Unit Code Mapping
- GLM uses integer unit codes in API response: 3→rolling_5h, 5→monthly, 6→rolling_7d
- Mapping implemented via `unitCodeToWindow` map[int]string
- Unknown unit codes silently skipped via `continue` in normalize loop (no panic)

### Resource Type Mapping
- GLM API provides `type` field directly as resource string (e.g., "tokens", "tool_calls")
- Resource is used AS-IS from the API response without transformation

### GLM API Endpoint
- Path: `/api/monitor/usage/quota/limit`
- Auth: `Authorization: Bearer <api_key>` header
- Timeout: 10 seconds via http.Client

### GLM Response Shape
```json
{
  "data": {
    "limits": [
      { "unit": 3, "total": 1000, "used": 500, "remaining": 500, "type": "tokens" }
    ]
  }
}
```

### Test Patterns Used
- Internal tests (package glm, not glm_test) access unexported types
- httptest.Server for mock API responses
- Tests verify: known units normalize correctly, unknown units skipped, HTTP errors return ScrapeSuccess=false, parse errors return ScrapeSuccess=false

## Kimi Provider Implementation (Task 3)

### Module Import Path
- Module path is `github.com/kexi/coding-plan-exporter` (not `github.com/MiniMax-container-network/...`)
- Must use correct module path when importing internal packages

### Kimi API Response Handling
- Kimi endpoint: `GET {base_url}/coding/v1/usages` with `Authorization: Bearer <api_key>`
- Response structure has `data` object with windows: monthly, daily, rolling_5h, rolling_7d, concurrent
- Each window has `limit`, `usage`, `remaining` fields that can be numeric OR `"unlimited"` string

### Unlimited Value Handling
- When limit or remaining is `"unlimited"` string: set `Unlimited=true` and leave `LimitValue`/`RemainingValue` as nil
- When limit or remaining is numeric: set the pointer to the numeric value and `Unlimited=false`
- `UsedValue` is always set if a numeric usage is available, even when limit/remaining are unlimited
- Never convert "unlimited" to -1, 0, or Inf

### Error Handling Pattern
- HTTP errors return a single record with `ScrapeSuccess=false` and `ScrapeError=error message`
- JSON parse errors return the same error record pattern
- Unknown windows (not in monthly/daily/rolling_5h/rolling_7d/concurrent) are silently skipped

## Post-Verification Fixes (Task 8 Continuation)

### Critical Fixes Applied After Final Verification Wave
1. **config.json MiniMax URL**: Changed from `https://api.minimax.com` to `https://www.minimax.com` to match plan contract
2. **data_age_seconds semantics**: Fixed to track time since last SUCCESSFUL scrape, not last attempt. Added `lastSuccessTimes map[string]float64` to Poller to track this separately.
3. **Pre-seed scrape_success=0**: Poller now initializes cache with placeholder records (`ScrapeSuccess=false`, `ScrapedAtUnixS=0`) for all accounts at startup, so metrics show `scrape_success=0` before first poll.
4. **Duration metrics populated**: `http_request_duration_seconds` and `last_poll_duration_seconds` are now measured and set in the poller.

### Implementation Details
- `lastSuccessTimes` is updated only on successful scrapes and preserved on failures
- `GetLastSuccessTimes()` returns a deep copy (like `GetSnapshot()`)
- `metrics.Update()` now accepts `lastSuccessTimes` as second parameter
- `SnapshotGetter` interface extended with `GetLastSuccessTimes()` method
- Background updater in httpserver updated to call both methods
- All tests updated to pass `lastSuccessTimes` to `Update()`
