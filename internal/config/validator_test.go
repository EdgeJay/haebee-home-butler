package config

import (
	"testing"
)

func TestValidateRuntimeConfig(t *testing.T) {
	valid := func() *RuntimeConfig {
		return &RuntimeConfig{
			GatewayPort:          8080,
			LogLevel:             "info",
			ConfigReloadInterval: 10,
			StandoffDuration:     "1h",
			WorkspaceDir:         "testWorkspace",
		}
	}

	tests := []struct {
		name    string
		cfg     *RuntimeConfig
		wantErr string
	}{
		{
			name: "valid config",
			cfg:  valid(),
		},
		{
			name:    "port zero",
			cfg:     &RuntimeConfig{GatewayPort: 0, LogLevel: "info", ConfigReloadInterval: 10},
			wantErr: "gateway_port 0 is outside valid range",
		},
		{
			name:    "port too high",
			cfg:     &RuntimeConfig{GatewayPort: 65536, LogLevel: "info", ConfigReloadInterval: 10},
			wantErr: "gateway_port 65536 is outside valid range",
		},
		{
			name: "port boundary low valid",
			cfg:  &RuntimeConfig{GatewayPort: 1, LogLevel: "info", ConfigReloadInterval: 10},
		},
		{
			name: "port boundary high valid",
			cfg:  &RuntimeConfig{GatewayPort: 65535, LogLevel: "info", ConfigReloadInterval: 10},
		},
		{
			name:    "empty log level",
			cfg:     &RuntimeConfig{GatewayPort: 8080, LogLevel: "", ConfigReloadInterval: 10},
			wantErr: "log_level must not be empty",
		},
		{
			name:    "invalid log level",
			cfg:     &RuntimeConfig{GatewayPort: 8080, LogLevel: "verbose", ConfigReloadInterval: 10},
			wantErr: `log_level "verbose" is not one of debug, info, warn, error`,
		},
		{
			name: "log level debug",
			cfg:  &RuntimeConfig{GatewayPort: 8080, LogLevel: "debug", ConfigReloadInterval: 10},
		},
		{
			name: "log level warn",
			cfg:  &RuntimeConfig{GatewayPort: 8080, LogLevel: "warn", ConfigReloadInterval: 10},
		},
		{
			name: "log level error",
			cfg:  &RuntimeConfig{GatewayPort: 8080, LogLevel: "error", ConfigReloadInterval: 10},
		},
		{
			name:    "reload interval zero",
			cfg:     &RuntimeConfig{GatewayPort: 8080, LogLevel: "info", ConfigReloadInterval: 0},
			wantErr: "config_reload_interval 0 must be at least 1 second",
		},
		{
			name:    "reload interval negative",
			cfg:     &RuntimeConfig{GatewayPort: 8080, LogLevel: "info", ConfigReloadInterval: -5},
			wantErr: "config_reload_interval -5 must be at least 1 second",
		},
		{
			name: "reload interval boundary valid",
			cfg:  &RuntimeConfig{GatewayPort: 8080, LogLevel: "info", ConfigReloadInterval: 1},
		},
		{
			name: "standoff duration absent is valid",
			cfg:  &RuntimeConfig{GatewayPort: 8080, LogLevel: "info", ConfigReloadInterval: 10, StandoffDuration: ""},
		},
		{
			name: "standoff duration valid",
			cfg:  &RuntimeConfig{GatewayPort: 8080, LogLevel: "info", ConfigReloadInterval: 10, StandoffDuration: "30m"},
		},
		{
			name:    "standoff duration invalid",
			cfg:     &RuntimeConfig{GatewayPort: 8080, LogLevel: "info", ConfigReloadInterval: 10, StandoffDuration: "notaduration"},
			wantErr: `standoff_duration "notaduration" is not a valid duration`,
		},
		{
			name: "workspace dir is valid",
			cfg:  &RuntimeConfig{GatewayPort: 8080, LogLevel: "info", ConfigReloadInterval: 10, StandoffDuration: "30m", WorkspaceDir: "testWorkspace"},
		},
		{
			name: "blank workspace_dir should default to workspace",
			cfg:  &RuntimeConfig{GatewayPort: 8080, LogLevel: "info", ConfigReloadInterval: 10, StandoffDuration: "30m", WorkspaceDir: ""},
		},
		{
			name: "max_history_turns zero is valid (use default)",
			cfg:  &RuntimeConfig{GatewayPort: 8080, LogLevel: "info", ConfigReloadInterval: 10, MaxHistoryTurns: 0},
		},
		{
			name: "max_history_turns positive is valid",
			cfg:  &RuntimeConfig{GatewayPort: 8080, LogLevel: "info", ConfigReloadInterval: 10, MaxHistoryTurns: 100},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateRuntimeConfig(tt.cfg)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tt.wantErr)
			}
			if !containsString(err.Error(), tt.wantErr) {
				t.Fatalf("error %q does not contain %q", err.Error(), tt.wantErr)
			}
		})
	}
}

func TestValidateChannelsConfig(t *testing.T) {
	valid := func() *ChannelsConfig {
		return &ChannelsConfig{
			Telegram: TelegramConfig{
				Token:          "bot123:abc",
				WebhookBaseURL: "https://example.com",
				OwnerID:        "1234567890",
			},
		}
	}

	tests := []struct {
		name    string
		cfg     *ChannelsConfig
		wantErr string
	}{
		{
			name: "valid config",
			cfg:  valid(),
		},
		{
			name: "empty token",
			cfg: &ChannelsConfig{Telegram: TelegramConfig{
				Token:          "",
				WebhookBaseURL: "https://example.com",
			}},
			wantErr: "telegram.token must not be empty",
		},
		{
			name: "empty webhook base url",
			cfg: &ChannelsConfig{Telegram: TelegramConfig{
				Token:          "bot123:abc",
				WebhookBaseURL: "",
				OwnerID:        "1234567890",
			}},
			wantErr: "telegram.webhook_base_url must not be empty",
		},
		{
			name: "empty owner_id",
			cfg: &ChannelsConfig{Telegram: TelegramConfig{
				Token:          "bot123:abc",
				WebhookBaseURL: "https://example.com",
				OwnerID:        "",
			}},
			wantErr: "telegram.owner_id must not be empty",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateChannelsConfig(tt.cfg)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tt.wantErr)
			}
			if !containsString(err.Error(), tt.wantErr) {
				t.Fatalf("error %q does not contain %q", err.Error(), tt.wantErr)
			}
		})
	}
}

func TestValidateRuntimeConfig_NegativeMaxHistoryTurns(t *testing.T) {
	cfg := &RuntimeConfig{
		GatewayPort:          8080,
		LogLevel:             "info",
		ConfigReloadInterval: 10,
		MaxHistoryTurns:      -1,
	}
	err := ValidateRuntimeConfig(cfg)
	if err == nil {
		t.Fatal("expected error for negative MaxHistoryTurns, got nil")
	}
	if !containsString(err.Error(), "max_history_turns") {
		t.Errorf("error %q does not mention max_history_turns", err.Error())
	}
}

func TestValidateRuntimeConfig_NegativeMemorySummaryThreshold(t *testing.T) {
	cfg := &RuntimeConfig{
		GatewayPort:            8080,
		LogLevel:               "info",
		ConfigReloadInterval:   10,
		MemorySummaryThreshold: -1,
	}
	err := ValidateRuntimeConfig(cfg)
	if err == nil {
		t.Fatal("expected error for negative MemorySummaryThreshold, got nil")
	}
	if !containsString(err.Error(), "memory_summary_threshold") {
		t.Errorf("error %q does not mention memory_summary_threshold", err.Error())
	}
}

func TestValidateRuntimeConfig_ZeroMemorySummaryThreshold(t *testing.T) {
	cfg := &RuntimeConfig{
		GatewayPort:            8080,
		LogLevel:               "info",
		ConfigReloadInterval:   10,
		MemorySummaryThreshold: 0,
	}
	err := ValidateRuntimeConfig(cfg)
	if err != nil {
		t.Fatalf("expected no error for zero MemorySummaryThreshold (use default), got: %v", err)
	}
}

func TestValidateRuntimeConfig_PositiveMemorySummaryThreshold(t *testing.T) {
	cfg := &RuntimeConfig{
		GatewayPort:            8080,
		LogLevel:               "info",
		ConfigReloadInterval:   10,
		MemorySummaryThreshold: 20,
	}
	err := ValidateRuntimeConfig(cfg)
	if err != nil {
		t.Fatalf("expected no error for positive MemorySummaryThreshold, got: %v", err)
	}
}

func containsString(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(substr) == 0 ||
		func() bool {
			for i := 0; i <= len(s)-len(substr); i++ {
				if s[i:i+len(substr)] == substr {
					return true
				}
			}
			return false
		}())
}
