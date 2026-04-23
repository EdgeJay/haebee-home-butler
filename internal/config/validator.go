package config

import (
	"errors"
	"fmt"
	"time"
)

var validLogLevels = map[string]struct{}{
	"debug": {},
	"info":  {},
	"warn":  {},
	"error": {},
}

// ValidateRuntimeConfig checks that cfg contains valid values for all required
// fields. It returns a descriptive error on the first violation found.
func ValidateRuntimeConfig(cfg *RuntimeConfig) error {
	if cfg.GatewayPort < 1 || cfg.GatewayPort > 65535 {
		return fmt.Errorf("runtime config: gateway_port %d is outside valid range 1–65535", cfg.GatewayPort)
	}
	if cfg.LogLevel == "" {
		return errors.New("runtime config: log_level must not be empty")
	}
	if _, ok := validLogLevels[cfg.LogLevel]; !ok {
		return fmt.Errorf("runtime config: log_level %q is not one of debug, info, warn, error", cfg.LogLevel)
	}
	if cfg.ConfigReloadInterval < 1 {
		return fmt.Errorf("runtime config: config_reload_interval %d must be at least 1 second", cfg.ConfigReloadInterval)
	}
	if cfg.StandoffDuration != "" {
		if _, err := time.ParseDuration(cfg.StandoffDuration); err != nil {
			return fmt.Errorf("runtime config: standoff_duration %q is not a valid duration: %w", cfg.StandoffDuration, err)
		}
	}
	if cfg.MaxHistoryTurns < 0 {
		return fmt.Errorf("runtime config: max_history_turns %d must not be negative (use 0 to apply the default)", cfg.MaxHistoryTurns)
	}
	if cfg.MemorySummaryThreshold < 0 {
		return fmt.Errorf("runtime config: memory_summary_threshold %d must not be negative (use 0 to apply the default)", cfg.MemorySummaryThreshold)
	}
	if cfg.WorkspaceDir == "" {
		cfg.WorkspaceDir = "workspace"
	}
	return nil
}

// ValidateChannelsConfig checks that cfg contains non-empty values for all
// required Telegram fields. It returns a descriptive error on the first
// violation found.
func ValidateChannelsConfig(cfg *ChannelsConfig) error {
	if cfg.Telegram.Token == "" {
		return errors.New("channels config: telegram.token must not be empty")
	}
	if cfg.Telegram.WebhookBaseURL == "" {
		return errors.New("channels config: telegram.webhook_base_url must not be empty")
	}
	if cfg.Telegram.OwnerID == "" {
		return errors.New("channels config: telegram.owner_id must not be empty")
	}
	return nil
}
