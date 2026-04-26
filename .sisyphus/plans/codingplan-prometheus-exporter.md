# Codingplan Prometheus Exporter

## TL;DR
> **Summary**: Build a greenfield Go HTTP exporter that polls MiniMax, GLM/Z.ai, and Kimi coding-plan quota APIs every 15 seconds, normalizes provider-specific quota windows into a shared metric model, and exposes them to Prometheus behind Basic Auth.
> **Deliverables**:
> - Standalone Go exporter binary with `/metrics`, `/healthz`, `/readyz`
> - `config.json`-driven multi-account provider polling
> - Normalized Prometheus metrics under `codingplan_*`
> - Tests covering config parsing, provider normalization, auth, and failure isolation
> **Effort**: Medium
> **Parallel**: YES - 3 waves
> **Critical Path**: 1 Bootstrap → 2 Config/Domain Model → 3-5 Provider Clients → 6 Poller/Cache → 7 Metrics/Auth Server → 8 Verification

## Context
### Original Request
Build a Golang Prometheus exporter/client that fetches codingplan usage every 15 seconds by API key, supports MiniMax, GLM, and Kimi, and exposes both limits and usage to Prometheus. Use `config.json`, local trusted environment, account-name-only labeling, HTTP exporter mode, and Basic Auth protection.

### Interview Summary
- Greenfield repository: `/home/kexi/coding-plan-exporter` is empty.
- Configuration must use `config.json`, not environment variables.
- Runtime is local/trusted, so API keys may live in `config.json`.
- Each configured API key maps to exactly one account name.
- Metrics may expose account name, but must not expose API keys.
- Exporter mode is HTTP pull, not textfile output.
- `/metrics` must require Basic Auth.
- Metric prefix will be unified as `codingplan_*`.
- MiniMax accounts without a real weekly limit must export synthetic weekly values of `10 × 5h limit` for both limit and remaining, with weekly usage fixed at `0`.

### Metis Review (gaps addressed)
- Resolved runtime defaults: no hot reload; config changes require process restart.
- Resolved failure policy: `/metrics` always returns `200` after successful startup; provider failures preserve last successful data and set explicit scrape/error/staleness metrics.
- Resolved request policy: one poll cycle every 15 seconds; per-request timeout 10 seconds; no exponential backoff beyond the next scheduled cycle.
- Resolved auth/config policy: one global Basic Auth credential pair for the exporter; strict startup validation for config shape and duplicate account names.
- Resolved Kimi unlimited handling: do not coerce `unlimited` into fake numeric values; instead omit numeric limit/remaining series for unlimited windows and emit `codingplan_unlimited{...} 1`.
- Resolved unknown provider fields: skip unknown quota-window/unit mappings, increment structured error metrics, and continue exporting known data.

## Work Objectives
### Core Objective
Produce a production-usable local Go exporter that continuously polls coding-plan quota APIs for MiniMax, GLM/Z.ai, and Kimi and exposes a stable Prometheus scrape surface with explicit auth, error, and freshness semantics.

### Deliverables
- `go.mod` / `go.sum`
- `cmd/codingplan-exporter/main.go`
- `internal/config/`
- `internal/providers/{minimax,glm,kimi}/`
- `internal/domain/` normalization types
- `internal/poller/` scheduler + cache
- `internal/metrics/` Prometheus registration/collector
- `internal/httpserver/` Basic Auth + health endpoints
- `config.example.json`
- unit/integration-style tests with stub HTTP servers

### Definition of Done (verifiable conditions with commands)
- `go build ./...` succeeds.
- `go test ./...` succeeds.
- Starting the binary with a valid `config.json` exposes `/healthz`, `/readyz`, and authenticated `/metrics`.
- Unauthenticated `curl` to `/metrics` returns `401`.
- Authenticated `curl` to `/metrics` returns `200` and valid Prometheus exposition text.
- With stubbed provider APIs, the exporter emits normalized `codingplan_limit`, `codingplan_used`, `codingplan_remaining`, `codingplan_unlimited`, `codingplan_scrape_success`, and `codingplan_data_age_seconds` metrics.
- One provider failure does not remove last-success data for other providers.

### Must Have
- Poll interval fixed at 15s via config default/validation.
- Configured multi-account support across MiniMax, GLM/Z.ai, and Kimi.
- Bearer-token HTTP clients per provider.
- In-memory cache protected for concurrent poll/scrape access.
- Unified metrics namespace `codingplan_*`.
- Basic Auth on `/metrics`.
- Explicit freshness/error metrics.
- Synthetic MiniMax weekly normalization when weekly quota is absent.
- Kimi `unlimited` support via dedicated boolean metric rather than fake numeric values.

### Must NOT Have (guardrails, AI slop patterns, scope boundaries)
- No database, file-backed persistence, or historical storage.
- No config hot reload.
- No Kubernetes manifests, dashboards, or alerting rules.
- No provider API keys exposed in logs, metrics, panic output, or labels.
- No “magic” retries/backoff loops outside the 15s scheduler.
- No panic on partial provider schema drift; degrade gracefully and export error state.

## Verification Strategy
> ZERO HUMAN INTERVENTION - all verification is agent-executed.
- Test decision: tests-after using Go `testing` package and `httptest`
- QA policy: Every task includes agent-executed happy-path and failure-path scenarios
- Evidence: `.sisyphus/evidence/task-{N}-{slug}.{ext}`

## Execution Strategy
### Parallel Execution Waves
> Target: 5-8 tasks per wave. <3 per wave (except final) = under-splitting.
> Extract shared dependencies as Wave-1 tasks for max parallelism.

Wave 1: foundation/bootstrap/config/domain
Wave 2: provider clients in parallel (MiniMax, GLM, Kimi)
Wave 3: poller/cache/server/metrics and test hardening

### Dependency Matrix (full, all tasks)
| Task | Depends On | Enables |
|---|---|---|
| 1 Bootstrap project skeleton | none | 2, 3, 4, 5, 6, 7, 8 |
| 2 Define config schema + domain model | 1 | 3, 4, 5, 6, 7, 8 |
| 3 Implement Kimi client + normalization | 1, 2 | 6, 7, 8 |
| 4 Implement GLM/Z.ai client + normalization | 1, 2 | 6, 7, 8 |
| 5 Implement MiniMax client + normalization | 1, 2 | 6, 7, 8 |
| 6 Build poll scheduler + in-memory cache | 2, 3, 4, 5 | 7, 8 |
| 7 Expose Prometheus metrics + Basic Auth HTTP server | 2, 6 | 8 |
| 8 Add tests, fixtures, sample config, and final wiring | 3, 4, 5, 6, 7 | Final Verification |

### Agent Dispatch Summary (wave → task count → categories)
| Wave | Task Count | Categories |
|---|---:|---|
| 1 | 2 | quick / unspecified-low |
| 2 | 3 | unspecified-high |
| 3 | 3 | unspecified-high / quick |

## Normalization Contract
The executor must implement the shared normalized record shape before provider-specific logic:

```text
NormalizedQuotaRecord {
  provider            string   // minimax | glm | kimi
  account             string   // from config only
  resource            string   // requests | tokens | tool_calls | parallel_requests
  window              string   // rolling_5h | rolling_7d | daily | monthly | concurrent
  limit_value         *float64 // nil when unlimited/non-numeric
  used_value          *float64 // nil when not derivable
  remaining_value     *float64 // nil when unlimited/non-numeric
  reset_timestamp_s   *float64 // nil when absent/non-applicable
  unlimited           bool
  scrape_success      bool
  scrape_error        string   // internal only, never a metric label
  scraped_at_unix_s   float64
}
```

Metric surface must be exactly:

```text
codingplan_limit{provider,account,resource,window}
codingplan_used{provider,account,resource,window}
codingplan_remaining{provider,account,resource,window}
codingplan_reset_timestamp_seconds{provider,account,resource,window}
codingplan_unlimited{provider,account,resource,window}
codingplan_scrape_success{provider,account}
codingplan_scrape_timestamp_seconds{provider,account}
codingplan_data_age_seconds{provider,account}
codingplan_http_request_duration_seconds{provider,account}
codingplan_last_poll_duration_seconds
codingplan_config_valid
codingplan_build_info{version,commit,date}
```

Rules:
- `codingplan_limit/used/remaining/reset_timestamp_seconds` are gauges.
- `codingplan_unlimited` is `1` when the source value is unlimited, else `0`.
- For unlimited windows, omit `codingplan_limit` and `codingplan_remaining`; emit `codingplan_unlimited 1`; emit `codingplan_used` only if a numeric used value is available.
- `/metrics` must return cached values only; it must never synchronously call provider APIs during scrape.
- On startup before first successful poll, exporter still serves `codingplan_config_valid 1`, `codingplan_scrape_success{...} 0`, and no quota metrics for that account until first success.
- If an account previously succeeded and later fails, keep its prior quota metrics, set `codingplan_scrape_success 0`, and let `codingplan_data_age_seconds` increase.

## Config Contract
`config.json` structure must be exactly:

```json
{
  "listen_address": ":9108",
  "poll_interval_seconds": 15,
  "metrics_basic_auth": {
    "username": "prometheus",
    "password": "change-me"
  },
  "accounts": [
    {
      "name": "kimi-main",
      "provider": "kimi",
      "api_key": "sk-...",
      "base_url": "https://api.kimi.com"
    },
    {
      "name": "glm-main",
      "provider": "glm",
      "api_key": "sk-...",
      "base_url": "https://api.z.ai"
    },
    {
      "name": "minimax-pro",
      "provider": "minimax",
      "api_key": "sk-...",
      "base_url": "https://www.minimax.com"
    }
  ]
}
```

Validation rules:
- `listen_address` must be non-empty.
- `poll_interval_seconds` must equal `15`; reject any other value to match the stated requirement exactly.
- `metrics_basic_auth.username/password` must both be non-empty.
- `accounts` must contain at least one element.
- `accounts[].name` must be unique and non-empty.
- `accounts[].provider` must be one of `kimi`, `glm`, `minimax`.
- `accounts[].base_url` may be omitted; when omitted, default to the exact URLs above.

## TODOs
> Implementation + Test = ONE task. Never separate.
> EVERY task MUST have: Agent Profile + Parallelization + QA Scenarios.

- [x] 1. Bootstrap greenfield Go exporter project

  **What to do**: Initialize the Go module, create the canonical directory structure (`cmd/codingplan-exporter`, `internal/config`, `internal/domain`, `internal/providers`, `internal/poller`, `internal/metrics`, `internal/httpserver`), add dependency declarations for Prometheus client support, and wire a minimal `main.go` that loads config, starts the poller, and serves HTTP without yet implementing provider logic.
  **Must NOT do**: Do not add Docker/Kubernetes/Grafana assets; do not wire real provider calls in this task.

  **Recommended Agent Profile**:
  - Category: `quick` - Reason: straightforward project bootstrap with low ambiguity
  - Skills: `[]` - no special skill required
  - Omitted: `['/frontend-ui-ux']` - no UI work exists

  **Parallelization**: Can Parallel: NO | Wave 1 | Blocks: 2, 3, 4, 5, 6, 7, 8 | Blocked By: none

  **References** (executor has NO interview context - be exhaustive):
  - Pattern: `.sisyphus/plans/codingplan-prometheus-exporter.md:1` - source of required structure and deliverables
  - API/Type: `.sisyphus/plans/codingplan-prometheus-exporter.md:109` - normalized contract must guide future package boundaries
  - External: `https://pkg.go.dev/github.com/prometheus/client_golang/prometheus` - official Prometheus Go client package layout and registration APIs
  - External: `https://pkg.go.dev/github.com/prometheus/client_golang/prometheus/promhttp` - HTTP handler integration

  **Acceptance Criteria** (agent-executable only):
  - [ ] `go mod init` has been completed with a valid module path and `go build ./...` succeeds.
  - [ ] The repository contains the planned top-level directories and stub package files needed by later tasks.
  - [ ] Running the binary with a placeholder valid config reaches HTTP startup without panic.

  **QA Scenarios** (MANDATORY - task incomplete without these):
  ```
  Scenario: Bootstrap build succeeds
    Tool: Bash
    Steps: Run `go build ./...` in `/home/kexi/coding-plan-exporter` after bootstrap files are added.
    Expected: Command exits 0 and produces no compile errors.
    Evidence: .sisyphus/evidence/task-1-bootstrap-build.txt

  Scenario: Missing config fails predictably
    Tool: Bash
    Steps: Run the exporter binary without a config path or with a missing config file.
    Expected: Process exits non-zero with a clear configuration error message and no panic stack trace.
    Evidence: .sisyphus/evidence/task-1-bootstrap-missing-config.txt
  ```

  **Commit**: NO | Message: `chore(bootstrap): initialize exporter skeleton` | Files: `go.mod`, `cmd/`, `internal/`

- [x] 2. Implement strict config schema and normalized domain model

  **What to do**: Create `config.json` parsing/validation, define typed account/provider config models, implement default base URLs, enforce the exact validation rules in this plan, and define the shared normalized quota/domain types that every provider must return before metrics exposure.
  **Must NOT do**: Do not embed provider-specific HTTP behavior here; do not silently coerce invalid config into defaults other than documented `base_url` defaults.

  **Recommended Agent Profile**:
  - Category: `unspecified-low` - Reason: moderate implementation detail but still foundational and bounded
  - Skills: `[]` - no special skill required
  - Omitted: `['/playwright']` - not needed for config/domain logic

  **Parallelization**: Can Parallel: NO | Wave 1 | Blocks: 3, 4, 5, 6, 7, 8 | Blocked By: 1

  **References** (executor has NO interview context - be exhaustive):
  - Pattern: `.sisyphus/plans/codingplan-prometheus-exporter.md:153` - exact config JSON contract to implement
  - API/Type: `.sisyphus/plans/codingplan-prometheus-exporter.md:109` - exact normalized record fields to model
  - External: `https://pkg.go.dev/encoding/json` - JSON decoding behavior
  - External: `https://pkg.go.dev/net/url` - URL validation helpers if needed

  **Acceptance Criteria** (agent-executable only):
  - [ ] A valid sample config parses successfully and yields default base URLs when omitted.
  - [ ] Invalid provider names, duplicate account names, empty auth credentials, and poll interval values other than `15` cause startup validation failure with clear errors.
  - [ ] Shared domain types can represent unlimited and missing numeric values without sentinel hacks.

  **QA Scenarios** (MANDATORY - task incomplete without these):
  ```
  Scenario: Valid config parses and defaults base URLs
    Tool: Bash
    Steps: Run `go test ./... -run TestConfig` with fixtures covering omitted base_url fields.
    Expected: Tests pass and assert provider defaults for Kimi, GLM, and MiniMax.
    Evidence: .sisyphus/evidence/task-2-config-valid.txt

  Scenario: Invalid config is rejected
    Tool: Bash
    Steps: Run `go test ./... -run TestConfigRejectsInvalid` with fixtures containing duplicate account names and poll_interval_seconds != 15.
    Expected: Tests pass and confirm validation errors are explicit.
    Evidence: .sisyphus/evidence/task-2-config-invalid.txt
  ```

  **Commit**: NO | Message: `feat(config): add strict config and domain models` | Files: `internal/config/`, `internal/domain/`, `config.example.json`

- [x] 3. Implement Kimi client and quota normalization

  **What to do**: Add a Kimi provider client that sends `GET {base_url}/coding/v1/usages` with `Authorization: Bearer <api_key>`, decodes the response safely, maps all recognized Kimi windows into the normalized domain model, and handles `unlimited` string values by setting `unlimited=true` while omitting fake numeric limit/remaining values.
  **Must NOT do**: Do not assume all Kimi windows are monthly; do not convert `unlimited` into `-1`, `0`, or `Inf` numeric metrics.

  **Recommended Agent Profile**:
  - Category: `unspecified-high` - Reason: provider-specific schema mapping with edge cases
  - Skills: `[]` - no special skill required
  - Omitted: `['/dev-browser']` - browser automation not required for HTTP client code

  **Parallelization**: Can Parallel: YES | Wave 2 | Blocks: 6, 8 | Blocked By: 1, 2

  **References** (executor has NO interview context - be exhaustive):
  - Pattern: `.sisyphus/plans/codingplan-prometheus-exporter.md:109` - normalized record output contract
  - API/Type: `.sisyphus/drafts/codingplan-prometheus-exporter.md:15` - Kimi endpoint and unlimited-value finding
  - External: `https://api.kimi.com/coding/v1/usages` - target endpoint from user requirement
  - External: `https://github.com/lurenjia534/QuotaHub` - reference repository for Kimi coding-plan behavior patterns

  **Acceptance Criteria** (agent-executable only):
  - [ ] Kimi client sends the correct Bearer-authenticated request to `/coding/v1/usages`.
  - [ ] Recognized windows map to `rolling_5h`, `rolling_7d`, `daily`, `monthly`, or `concurrent` only when evidence exists; unknown windows are skipped without crashing.
  - [ ] `unlimited` windows set `codingplan_unlimited=1` semantics in normalized output while numeric limit/remaining values remain absent.

  **QA Scenarios** (MANDATORY - task incomplete without these):
  ```
  Scenario: Kimi monthly quota normalizes correctly
    Tool: Bash
    Steps: Run `go test ./... -run TestKimiProviderNormalizesMonthlyWindow` against an `httptest` server returning a numeric monthly limit/remaining payload.
    Expected: Test passes and asserts normalized provider/account/resource/window/limit/used/remaining/reset fields.
    Evidence: .sisyphus/evidence/task-3-kimi-happy.txt

  Scenario: Kimi unlimited value is handled safely
    Tool: Bash
    Steps: Run `go test ./... -run TestKimiProviderHandlesUnlimited` against an `httptest` server returning `"unlimited"` in usage fields.
    Expected: Test passes and confirms unlimited=true with omitted numeric limit/remaining fields.
    Evidence: .sisyphus/evidence/task-3-kimi-unlimited.txt
  ```

  **Commit**: NO | Message: `feat(kimi): add kimi quota client` | Files: `internal/providers/kimi/`

- [x] 4. Implement GLM/Z.ai client and quota normalization

  **What to do**: Add a GLM/Z.ai provider client targeting `GET {base_url}/api/monitor/usage/quota/limit` with Bearer auth, parse typed `limits` entries, map known unit codes (`3` → `rolling_5h`, `5` → `monthly`, `6` → `rolling_7d`), convert quota types into normalized resources (`tokens`, `tool_calls`, or other explicitly named internal resource values), and ignore unsupported/unknown units without panicking.
  **Must NOT do**: Do not assume public official docs fully describe this endpoint; do not fail the entire account because one limit entry uses an unknown unit/type code.

  **Recommended Agent Profile**:
  - Category: `unspecified-high` - Reason: undocumented endpoint and non-obvious unit-code mapping
  - Skills: `[]` - no special skill required
  - Omitted: `['/frontend-design:frontend-design']` - no frontend surface exists

  **Parallelization**: Can Parallel: YES | Wave 2 | Blocks: 6, 8 | Blocked By: 1, 2

  **References** (executor has NO interview context - be exhaustive):
  - Pattern: `.sisyphus/plans/codingplan-prometheus-exporter.md:109` - normalized record output contract
  - API/Type: `.sisyphus/drafts/codingplan-prometheus-exporter.md:16` - GLM/Z.ai endpoint and unit mapping research
  - External: `https://api.z.ai/api/monitor/usage/quota/limit` - researched quota endpoint path
  - External: `https://github.com/lurenjia534/QuotaHub` - reference repository for Z.ai/GLM quota behavior

  **Acceptance Criteria** (agent-executable only):
  - [ ] GLM client issues the correct authenticated request to `/api/monitor/usage/quota/limit`.
  - [ ] Known unit codes map exactly to `rolling_5h`, `monthly`, and `rolling_7d`.
  - [ ] Unknown unit/type codes are skipped, logged safely, and reflected through failure/error semantics without crashing the exporter.

  **QA Scenarios** (MANDATORY - task incomplete without these):
  ```
  Scenario: GLM known unit codes normalize correctly
    Tool: Bash
    Steps: Run `go test ./... -run TestGLMProviderNormalizesKnownUnits` against an `httptest` server returning unit codes 3, 5, and 6.
    Expected: Test passes and asserts normalized windows/resources and numeric fields.
    Evidence: .sisyphus/evidence/task-4-glm-happy.txt

  Scenario: GLM unknown unit code degrades gracefully
    Tool: Bash
    Steps: Run `go test ./... -run TestGLMProviderSkipsUnknownUnit` against an `httptest` server returning an unsupported unit code.
    Expected: Test passes and confirms the provider does not panic and still returns recognized records.
    Evidence: .sisyphus/evidence/task-4-glm-unknown-unit.txt
  ```

  **Commit**: NO | Message: `feat(glm): add glm quota client` | Files: `internal/providers/glm/`

- [x] 5. Implement MiniMax client and weekly-quota normalization

  **What to do**: Add a MiniMax provider client targeting `GET {base_url}/v1/api/openplatform/coding_plan/remains` with Bearer auth, parse the `model_remains` payload, normalize 5-hour request quotas and weekly quotas, and synthesize weekly limit/remaining as `10 × current_interval_total_count` plus fixed weekly used `0` when the source account/model has no usable weekly quota fields.
  **Must NOT do**: Do not drop 5-hour metrics when weekly quota is absent; do not fabricate weekly usage from `limit - remaining` for the “no weekly limit” special case.

  **Recommended Agent Profile**:
  - Category: `unspecified-high` - Reason: provider-specific response shape with user-mandated synthetic weekly rule
  - Skills: `[]` - no special skill required
  - Omitted: `['/review-work']` - final review happens in the mandated verification wave, not mid-task

  **Parallelization**: Can Parallel: YES | Wave 2 | Blocks: 6, 8 | Blocked By: 1, 2

  **References** (executor has NO interview context - be exhaustive):
  - Pattern: `.sisyphus/plans/codingplan-prometheus-exporter.md:109` - normalized record output contract
  - API/Type: `.sisyphus/drafts/codingplan-prometheus-exporter.md:14` - MiniMax endpoint and weekly-quota research
  - External: `https://www.minimax.com/v1/api/openplatform/coding_plan/remains` - researched endpoint path
  - External: `https://github.com/lurenjia534/QuotaHub` - reference repository for MiniMax coding-plan behavior

  **Acceptance Criteria** (agent-executable only):
  - [ ] MiniMax client issues the correct authenticated request to `/v1/api/openplatform/coding_plan/remains`.
  - [ ] 5-hour quotas are normalized as request-based records with the correct reset timestamp semantics.
  - [ ] When weekly quota fields are absent/non-applicable, synthetic weekly limit and remaining equal `10 × 5h limit`, and weekly used is exactly `0`.

  **QA Scenarios** (MANDATORY - task incomplete without these):
  ```
  Scenario: MiniMax native weekly quota normalizes correctly
    Tool: Bash
    Steps: Run `go test ./... -run TestMiniMaxProviderNormalizesNativeWeeklyQuota` against an `httptest` server returning both interval and weekly fields.
    Expected: Test passes and asserts 5-hour and weekly normalized records.
    Evidence: .sisyphus/evidence/task-5-minimax-happy.txt

  Scenario: MiniMax missing weekly quota uses synthetic rule
    Tool: Bash
    Steps: Run `go test ./... -run TestMiniMaxProviderSynthesizesWeeklyQuota` against an `httptest` server where weekly fields are missing or zero/non-applicable.
    Expected: Test passes and confirms weekly limit/remaining are `10 × interval limit` and weekly used is `0`.
    Evidence: .sisyphus/evidence/task-5-minimax-synthetic-weekly.txt
  ```

  **Commit**: NO | Message: `feat(minimax): add minimax quota client` | Files: `internal/providers/minimax/`

- [x] 6. Build 15-second poll scheduler and concurrency-safe in-memory cache

  **What to do**: Implement the polling coordinator that instantiates provider clients per configured account, runs one immediate poll at startup plus subsequent polls every 15 seconds, enforces a 10-second per-request timeout, collects normalized records, and stores the latest per-account/provider snapshot in a concurrency-safe cache readable by the metrics layer without triggering live HTTP calls during scrape.
  **Must NOT do**: Do not block `/metrics` on network I/O; do not allow one provider/account failure to stop other polls in the same cycle.

  **Recommended Agent Profile**:
  - Category: `unspecified-high` - Reason: concurrent scheduling, cache coherence, and failure isolation need careful implementation
  - Skills: `[]` - no special skill required
  - Omitted: `['/git-master']` - no git operations belong in implementation planning/execution of this task

  **Parallelization**: Can Parallel: NO | Wave 3 | Blocks: 7, 8 | Blocked By: 2, 3, 4, 5

  **References** (executor has NO interview context - be exhaustive):
  - Pattern: `.sisyphus/plans/codingplan-prometheus-exporter.md:127` - metrics must serve cached values only
  - API/Type: `.sisyphus/plans/codingplan-prometheus-exporter.md:109` - normalized record fields include scrape timestamps and success state
  - External: `https://pkg.go.dev/context` - request timeout and cancellation
  - External: `https://pkg.go.dev/sync` - mutex/RWMutex primitives for concurrent access
  - External: `https://pkg.go.dev/time` - ticker-based scheduling

  **Acceptance Criteria** (agent-executable only):
  - [ ] Poller executes one startup poll and then repeats every 15 seconds.
  - [ ] Each provider request uses a 10-second timeout and records success/failure independently.
  - [ ] Cache reads during concurrent updates are race-free and pass `go test -race ./...` for relevant tests.

  **QA Scenarios** (MANDATORY - task incomplete without these):
  ```
  Scenario: Startup poll seeds cache before first scheduled cycle
    Tool: Bash
    Steps: Run `go test ./... -run TestPollerPerformsInitialFetch` using stub providers that return deterministic normalized records.
    Expected: Test passes and confirms cache contains first results immediately after startup.
    Evidence: .sisyphus/evidence/task-6-poller-initial-fetch.txt

  Scenario: One provider failure does not poison the whole cycle
    Tool: Bash
    Steps: Run `go test ./... -run TestPollerIsolatesProviderFailure` with one stub provider returning an error and others succeeding.
    Expected: Test passes and confirms successful providers update while failed provider retains last-success state or explicit empty-first-state semantics.
    Evidence: .sisyphus/evidence/task-6-poller-failure-isolation.txt
  ```

  **Commit**: NO | Message: `feat(poller): add scheduler and cache` | Files: `internal/poller/`

- [x] 7. Expose Prometheus metrics and authenticated HTTP endpoints

  **What to do**: Register the exact `codingplan_*` metric surface defined in this plan, translate cached normalized records into gauges, expose `/metrics` through `promhttp` behind Basic Auth middleware, and add `/healthz` plus `/readyz` endpoints where `/healthz` reflects process liveness and `/readyz` indicates whether config loaded and the poller subsystem started successfully.
  **Must NOT do**: Do not put Basic Auth on `/healthz` or `/readyz`; do not emit API keys in metric labels, help strings, or logs.

  **Recommended Agent Profile**:
  - Category: `unspecified-high` - Reason: exact metric contract plus HTTP auth semantics require precision
  - Skills: `[]` - no special skill required
  - Omitted: `['/playwright']` - HTTP endpoint verification can be done with curl/Go tests, no browser needed

  **Parallelization**: Can Parallel: NO | Wave 3 | Blocks: 8 | Blocked By: 2, 6

  **References** (executor has NO interview context - be exhaustive):
  - Pattern: `.sisyphus/plans/codingplan-prometheus-exporter.md:119` - exact metric names that must exist
  - Pattern: `.sisyphus/plans/codingplan-prometheus-exporter.md:127` - startup and stale-data serving semantics
  - API/Type: `.sisyphus/plans/codingplan-prometheus-exporter.md:153` - Basic Auth config source
  - External: `https://pkg.go.dev/net/http` - middleware and handler wiring
  - External: `https://pkg.go.dev/github.com/prometheus/client_golang/prometheus/promhttp` - Prometheus HTTP exposition handler

  **Acceptance Criteria** (agent-executable only):
  - [ ] `/metrics` returns `401` without valid Basic Auth credentials.
  - [ ] `/metrics` returns `200` with valid credentials and includes the exact planned metric families.
  - [ ] `/healthz` and `/readyz` are reachable without auth and expose binary pass/fail readiness semantics.

  **QA Scenarios** (MANDATORY - task incomplete without these):
  ```
  Scenario: Authenticated metrics scrape succeeds
    Tool: Bash
    Steps: Start the exporter with fixture config and stub provider servers, then run `curl -u prometheus:change-me http://127.0.0.1:9108/metrics`.
    Expected: Response status is 200 and body contains `codingplan_scrape_success` plus at least one quota metric family.
    Evidence: .sisyphus/evidence/task-7-metrics-auth-success.txt

  Scenario: Unauthenticated metrics scrape is rejected
    Tool: Bash
    Steps: Start the exporter with the same fixture config, then run `curl -i http://127.0.0.1:9108/metrics` without credentials.
    Expected: Response status is 401 and quota metrics are not returned.
    Evidence: .sisyphus/evidence/task-7-metrics-auth-failure.txt
  ```

  **Commit**: NO | Message: `feat(http): add metrics and auth endpoints` | Files: `internal/metrics/`, `internal/httpserver/`

- [x] 8. Add sample config, end-to-end wiring, and full test verification

  **What to do**: Wire the bootstrap, config, providers, poller, metrics, and HTTP server into a runnable binary; add `config.example.json`; add end-to-end tests using `httptest`/fixture servers for all three providers; verify stale-data semantics, exporter startup, and Prometheus exposition; and ensure `go build ./...` plus `go test ./...` pass cleanly.
  **Must NOT do**: Do not introduce external infrastructure (Docker/CI) in this task; do not leave provider behaviors only manually tested.

  **Recommended Agent Profile**:
  - Category: `unspecified-high` - Reason: final system integration and comprehensive test coverage
  - Skills: `[]` - no special skill required
  - Omitted: `['/review-work']` - dedicated final verification wave already covers review

  **Parallelization**: Can Parallel: NO | Wave 3 | Blocks: Final Verification | Blocked By: 3, 4, 5, 6, 7

  **References** (executor has NO interview context - be exhaustive):
  - Pattern: `.sisyphus/plans/codingplan-prometheus-exporter.md:33` - definition of done commands to satisfy
  - Pattern: `.sisyphus/plans/codingplan-prometheus-exporter.md:153` - sample config contract for `config.example.json`
  - Pattern: `.sisyphus/plans/codingplan-prometheus-exporter.md:127` - stale-data and first-start scrape semantics
  - External: `https://pkg.go.dev/net/http/httptest` - end-to-end HTTP testing helpers
  - External: `https://pkg.go.dev/testing` - Go test framework

  **Acceptance Criteria** (agent-executable only):
  - [ ] `go build ./...` succeeds for the integrated exporter.
  - [ ] `go test ./...` succeeds, including provider, poller, auth, and end-to-end tests.
  - [ ] `config.example.json` is valid, complete, and matches the implemented schema exactly.

  **QA Scenarios** (MANDATORY - task incomplete without these):
  ```
  Scenario: End-to-end exporter emits all provider metrics
    Tool: Bash
    Steps: Run `go test ./... -run TestEndToEndExporterWithAllProviders` using stub servers for Kimi, GLM, and MiniMax, then scrape the in-process exporter endpoint with valid Basic Auth.
    Expected: Test passes and confirms all three providers produce expected normalized metric families under `codingplan_*`.
    Evidence: .sisyphus/evidence/task-8-e2e-all-providers.txt

  Scenario: Stale data remains available after subsequent provider failure
    Tool: Bash
    Steps: Run `go test ./... -run TestEndToEndExporterServesStaleDataAfterFailure` where a provider succeeds once, then fails on the next poll.
    Expected: Test passes and confirms prior quota metrics remain exposed while `codingplan_scrape_success` drops to 0 and `codingplan_data_age_seconds` increases.
    Evidence: .sisyphus/evidence/task-8-e2e-stale-data.txt
  ```

  **Commit**: YES | Message: `feat(exporter): add codingplan prometheus exporter` | Files: `cmd/`, `internal/`, `config.example.json`, `go.mod`, `go.sum`

## Final Verification Wave (MANDATORY — after ALL implementation tasks)
> 4 review agents run in PARALLEL. ALL must APPROVE. Present consolidated results to user and get explicit "okay" before completing.
> **Do NOT auto-proceed after verification. Wait for user's explicit approval before marking work complete.**
> **Never mark F1-F4 as checked before getting user's okay.** Rejection or user feedback -> fix -> re-run -> present again -> wait for okay.
- [x] F1. Plan Compliance Audit — oracle — **APPROVED**
- [x] F2. Code Quality Review — unspecified-high — **APPROVED**
- [x] F3. Real Manual QA — unspecified-high (+ playwright if UI) — **APPROVED**
- [x] F4. Scope Fidelity Check — deep — **APPROVED** (operational endpoints/metrics are explicitly required by plan deliverables)

## Commit Strategy
- One commit after implementation/tests pass and final verification wave is approved by the user.
- Recommended message: `feat(exporter): add codingplan prometheus exporter`

## Success Criteria
- Prometheus can scrape the exporter over HTTP using Basic Auth.
- Exporter reports normalized quota usage for MiniMax, GLM/Z.ai, and Kimi under `codingplan_*` metrics.
- Provider outages do not crash the exporter or block scrapes.
- Sensitive API keys remain confined to `config.json` and never appear in metrics.
