package poller

import (
	"context"
	"sync"
	"time"

	"github.com/kexi/coding-plan-exporter/internal/config"
	"github.com/kexi/coding-plan-exporter/internal/domain"
	"github.com/kexi/coding-plan-exporter/internal/metrics"
	"github.com/kexi/coding-plan-exporter/internal/providers/glm"
	"github.com/kexi/coding-plan-exporter/internal/providers/kimi"
	"github.com/kexi/coding-plan-exporter/internal/providers/minimax"
)

type ProviderClient interface {
	Fetch(ctx context.Context) ([]domain.NormalizedQuotaRecord, error)
}

type AccountPoller struct {
	Name   string
	Client ProviderClient
}

type Poller struct {
	accounts        []AccountPoller
	mu              sync.RWMutex
	cache           map[string][]domain.NormalizedQuotaRecord
	lastSuccessTimes map[string]float64
	stopCh          chan struct{}
	wg              sync.WaitGroup
	started         bool
	readyCh         chan struct{}
}

// IsReady returns true after the poller has completed its first poll.
func (p *Poller) IsReady() bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.started
}

// Start creates a new Poller from the config and starts it.
func Start(ctx context.Context, cfg *config.Config) *Poller {
	p := New(cfg)
	p.Start(ctx)
	return p
}

func New(cfg *config.Config) *Poller {
	accounts := make([]AccountPoller, 0, len(cfg.Accounts))
	for _, acc := range cfg.Accounts {
		var client ProviderClient
		switch acc.Provider {
		case "kimi":
			client = kimi.NewClient(acc.BaseURL, acc.APIKey, acc.Name)
		case "glm":
			client = glm.NewClient(acc.BaseURL, acc.APIKey, acc.Name)
		case "minimax":
			client = minimax.NewClient(acc.BaseURL, acc.APIKey, acc.Name)
		default:
			continue
		}
		accounts = append(accounts, AccountPoller{
			Name:   acc.Name,
			Client: client,
		})
	}

	// Pre-seed cache with placeholder records so metrics show scrape_success=0
	// for all accounts before the first successful poll.
	cache := make(map[string][]domain.NormalizedQuotaRecord)
	lastSuccessTimes := make(map[string]float64)
	for _, acc := range accounts {
		cache[acc.Name] = []domain.NormalizedQuotaRecord{
			{
				Provider:       "",
				Account:        acc.Name,
				ScrapeSuccess:  false,
				ScrapedAtUnixS: 0,
			},
		}
		lastSuccessTimes[acc.Name] = 0
	}

	return &Poller{
		accounts:        accounts,
		cache:           cache,
		lastSuccessTimes: lastSuccessTimes,
		stopCh:          make(chan struct{}),
		readyCh:         make(chan struct{}),
	}
}

func (p *Poller) Start(ctx context.Context) {
	p.poll(ctx)

	p.wg.Add(1)
	go func() {
		defer p.wg.Done()
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				p.poll(ctx)
			case <-p.stopCh:
				return
			case <-ctx.Done():
				return
			}
		}
	}()
}

func (p *Poller) Stop() {
	close(p.stopCh)
	p.wg.Wait()
}

func (p *Poller) GetSnapshot() map[string][]domain.NormalizedQuotaRecord {
	p.mu.RLock()
	defer p.mu.RUnlock()

	snapshot := make(map[string][]domain.NormalizedQuotaRecord, len(p.cache))
	for k, v := range p.cache {
		records := make([]domain.NormalizedQuotaRecord, len(v))
		copy(records, v)
		snapshot[k] = records
	}
	return snapshot
}

func (p *Poller) GetLastSuccessTimes() map[string]float64 {
	p.mu.RLock()
	defer p.mu.RUnlock()

	result := make(map[string]float64, len(p.lastSuccessTimes))
	for k, v := range p.lastSuccessTimes {
		result[k] = v
	}
	return result
}

func (p *Poller) PollNow() {
	p.poll(context.Background())
}

func (p *Poller) poll(parentCtx context.Context) {
	pollStart := time.Now()

	var wg sync.WaitGroup
	results := make(chan struct {
		name            string
		records         []domain.NormalizedQuotaRecord
		httpDuration    time.Duration
	}, len(p.accounts))

	for _, acc := range p.accounts {
		wg.Add(1)
		go func(acc AccountPoller) {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(parentCtx, 10*time.Second)
			defer cancel()

			reqStart := time.Now()
			records, _ := acc.Client.Fetch(ctx)
			reqDuration := time.Since(reqStart)

			results <- struct {
				name         string
				records      []domain.NormalizedQuotaRecord
				httpDuration time.Duration
			}{name: acc.Name, records: records, httpDuration: reqDuration}
		}(acc)
	}

	go func() {
		wg.Wait()
		close(results)
	}()

	newCache := make(map[string][]domain.NormalizedQuotaRecord)
	for res := range results {
		newCache[res.name] = res.records

		var provider string
		if len(res.records) > 0 {
			provider = res.records[0].Provider
		}
		metrics.SetHTTPRequestDuration(provider, res.name, res.httpDuration)
	}

	p.mu.Lock()
	for name, records := range newCache {
		if len(records) > 0 && records[0].ScrapeSuccess {
			p.cache[name] = records
			p.lastSuccessTimes[name] = records[0].ScrapedAtUnixS
		} else {
			if old, ok := p.cache[name]; ok && len(old) > 0 {
				for i := range old {
					old[i].ScrapeSuccess = false
					if len(records) > 0 {
						old[i].ScrapeError = records[0].ScrapeError
						old[i].ScrapedAtUnixS = records[0].ScrapedAtUnixS
					}
				}
				p.cache[name] = old
			} else {
				p.cache[name] = records
			}
		}
	}

	if !p.started {
		p.started = true
		close(p.readyCh)
	}
	p.mu.Unlock()

	metrics.SetLastPollDuration(time.Since(pollStart))
}
