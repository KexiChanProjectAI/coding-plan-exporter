package config

import (
	"os"
	"testing"
)

func TestConfigValid(t *testing.T) {
	cfg := `{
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
				"api_key": "sk-kimi-test"
			},
			{
				"name": "glm-main",
				"provider": "glm",
				"api_key": "sk-glm-test",
				"base_url": "https://api.z.ai"
			}
		]
	}`

	tmp, err := os.CreateTemp("", "config-*.json")
	if err != nil {
		t.Fatalf("creating temp file: %v", err)
	}
	defer os.Remove(tmp.Name())

	if _, err := tmp.WriteString(cfg); err != nil {
		t.Fatalf("writing temp file: %v", err)
	}
	tmp.Close()

	loaded, err := Load(tmp.Name())
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if loaded.ListenAddress != ":9108" {
		t.Errorf("ListenAddress = %q, want %q", loaded.ListenAddress, ":9108")
	}
	if loaded.PollIntervalSeconds != 15 {
		t.Errorf("PollIntervalSeconds = %d, want 15", loaded.PollIntervalSeconds)
	}
	if loaded.MetricsBasicAuth.Username != "prometheus" {
		t.Errorf("Username = %q, want %q", loaded.MetricsBasicAuth.Username, "prometheus")
	}
	if loaded.MetricsBasicAuth.Password != "change-me" {
		t.Errorf("Password = %q, want %q", loaded.MetricsBasicAuth.Password, "change-me")
	}
	if len(loaded.Accounts) != 2 {
		t.Fatalf("len(Accounts) = %d, want 2", len(loaded.Accounts))
	}

	if loaded.Accounts[0].Name != "kimi-main" {
		t.Errorf("Accounts[0].Name = %q, want %q", loaded.Accounts[0].Name, "kimi-main")
	}
	if loaded.Accounts[0].Provider != "kimi" {
		t.Errorf("Accounts[0].Provider = %q, want %q", loaded.Accounts[0].Provider, "kimi")
	}
	if loaded.Accounts[0].BaseURL != "https://api.kimi.com" {
		t.Errorf("Accounts[0].BaseURL = %q, want %q (default)", loaded.Accounts[0].BaseURL, "https://api.kimi.com")
	}

	if loaded.Accounts[1].Name != "glm-main" {
		t.Errorf("Accounts[1].Name = %q, want %q", loaded.Accounts[1].Name, "glm-main")
	}
	if loaded.Accounts[1].BaseURL != "https://api.z.ai" {
		t.Errorf("Accounts[1].BaseURL = %q, want %q (explicit)", loaded.Accounts[1].BaseURL, "https://api.z.ai")
	}
}

func TestConfigRejectsInvalid(t *testing.T) {
	tests := []struct {
		name    string
		json    string
		wantErr string
	}{
		{
			name: "empty_listen_address",
			json: `{
				"listen_address": "",
				"poll_interval_seconds": 15,
				"metrics_basic_auth": { "username": "u", "password": "p" },
				"accounts": [{ "name": "a", "provider": "kimi", "api_key": "k" }]
			}`,
			wantErr: "listen_address is required",
		},
		{
			name: "poll_interval_not_15",
			json: `{
				"listen_address": ":9108",
				"poll_interval_seconds": 30,
				"metrics_basic_auth": { "username": "u", "password": "p" },
				"accounts": [{ "name": "a", "provider": "kimi", "api_key": "k" }]
			}`,
			wantErr: "poll_interval_seconds must be 15",
		},
		{
			name: "poll_interval_zero",
			json: `{
				"listen_address": ":9108",
				"poll_interval_seconds": 0,
				"metrics_basic_auth": { "username": "u", "password": "p" },
				"accounts": [{ "name": "a", "provider": "kimi", "api_key": "k" }]
			}`,
			wantErr: "poll_interval_seconds must be 15",
		},
		{
			name: "empty_username",
			json: `{
				"listen_address": ":9108",
				"poll_interval_seconds": 15,
				"metrics_basic_auth": { "username": "", "password": "p" },
				"accounts": [{ "name": "a", "provider": "kimi", "api_key": "k" }]
			}`,
			wantErr: "metrics_basic_auth.username is required",
		},
		{
			name: "empty_password",
			json: `{
				"listen_address": ":9108",
				"poll_interval_seconds": 15,
				"metrics_basic_auth": { "username": "u", "password": "" },
				"accounts": [{ "name": "a", "provider": "kimi", "api_key": "k" }]
			}`,
			wantErr: "metrics_basic_auth.password is required",
		},
		{
			name: "no_accounts",
			json: `{
				"listen_address": ":9108",
				"poll_interval_seconds": 15,
				"metrics_basic_auth": { "username": "u", "password": "p" },
				"accounts": []
			}`,
			wantErr: "accounts must contain at least one element",
		},
		{
			name: "empty_account_name",
			json: `{
				"listen_address": ":9108",
				"poll_interval_seconds": 15,
				"metrics_basic_auth": { "username": "u", "password": "p" },
				"accounts": [{ "name": "", "provider": "kimi", "api_key": "k" }]
			}`,
			wantErr: "account name cannot be empty",
		},
		{
			name: "duplicate_account_names",
			json: `{
				"listen_address": ":9108",
				"poll_interval_seconds": 15,
				"metrics_basic_auth": { "username": "u", "password": "p" },
				"accounts": [
					{ "name": "a", "provider": "kimi", "api_key": "k" },
					{ "name": "a", "provider": "glm", "api_key": "g" }
				]
			}`,
			wantErr: "duplicate account name: a",
		},
		{
			name: "invalid_provider",
			json: `{
				"listen_address": ":9108",
				"poll_interval_seconds": 15,
				"metrics_basic_auth": { "username": "u", "password": "p" },
				"accounts": [{ "name": "a", "provider": "unknown", "api_key": "k" }]
			}`,
			wantErr: `invalid provider "unknown"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmp, err := os.CreateTemp("", "config-*.json")
			if err != nil {
				t.Fatalf("creating temp file: %v", err)
			}
			defer os.Remove(tmp.Name())

			if _, err := tmp.WriteString(tt.json); err != nil {
				t.Fatalf("writing temp file: %v", err)
			}
			tmp.Close()

			_, err = Load(tmp.Name())
			if err == nil {
				t.Fatalf("Load() expected error containing %q, got nil", tt.wantErr)
			}
			if !contains(err.Error(), tt.wantErr) {
				t.Errorf("Load() error = %q, want error containing %q", err.Error(), tt.wantErr)
			}
		})
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > 0 && containsHelper(s, substr))
}

func containsHelper(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}