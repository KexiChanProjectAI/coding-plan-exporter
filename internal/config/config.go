// Package config provides configuration loading and validation.
package config

import (
	"encoding/json"
	"fmt"
	"os"
)

var defaultBaseURLs = map[string]string{
	"kimi":    "https://api.kimi.com",
	"glm":     "https://api.z.ai",
	"minimax": "https://www.minimax.com",
}

var validProviders = map[string]bool{
	"kimi":    true,
	"glm":     true,
	"minimax": true,
}

type Config struct {
	ListenAddress        string          `json:"listen_address"`
	PollIntervalSeconds  int             `json:"poll_interval_seconds"`
	MetricsBasicAuth     BasicAuthConfig `json:"metrics_basic_auth"`
	Accounts             []AccountConfig `json:"accounts"`
}

type BasicAuthConfig struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type AccountConfig struct {
	Name     string `json:"name"`
	Provider string `json:"provider"`
	APIKey   string `json:"api_key"`
	BaseURL  string `json:"base_url"`
}

func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading config file: %w", err)
	}

	var cfg Config
	if err := parseConfig(data, &cfg); err != nil {
		return nil, fmt.Errorf("parsing config: %w", err)
	}

	applyDefaults(&cfg)

	if err := validate(&cfg); err != nil {
		return nil, fmt.Errorf("config validation: %w", err)
	}

	return &cfg, nil
}

func parseConfig(data []byte, cfg *Config) error {
	return json.Unmarshal(data, cfg)
}

func applyDefaults(cfg *Config) {
	for i := range cfg.Accounts {
		if cfg.Accounts[i].BaseURL == "" {
			if url, ok := defaultBaseURLs[cfg.Accounts[i].Provider]; ok {
				cfg.Accounts[i].BaseURL = url
			}
		}
	}
}

func validate(cfg *Config) error {
	if cfg.ListenAddress == "" {
		return fmt.Errorf("listen_address is required")
	}

	if cfg.PollIntervalSeconds != 15 {
		return fmt.Errorf("poll_interval_seconds must be 15, got %d", cfg.PollIntervalSeconds)
	}

	if cfg.MetricsBasicAuth.Username == "" {
		return fmt.Errorf("metrics_basic_auth.username is required")
	}
	if cfg.MetricsBasicAuth.Password == "" {
		return fmt.Errorf("metrics_basic_auth.password is required")
	}

	if len(cfg.Accounts) == 0 {
		return fmt.Errorf("accounts must contain at least one element")
	}

	seenNames := make(map[string]bool)
	for _, acc := range cfg.Accounts {
		if acc.Name == "" {
			return fmt.Errorf("account name cannot be empty")
		}
		if seenNames[acc.Name] {
			return fmt.Errorf("duplicate account name: %s", acc.Name)
		}
		seenNames[acc.Name] = true

		if !validProviders[acc.Provider] {
			return fmt.Errorf("account %q: invalid provider %q, must be one of kimi, glm, minimax", acc.Name, acc.Provider)
		}
	}

	return nil
}