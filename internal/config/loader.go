package config

import (
	"bytes"
	"fmt"
	"os"
	"regexp"

	"go.yaml.in/yaml/v4"
)

type ChannelType string

func (ct ChannelType) String() string {
	return string(ct)
}

const (
	ChannelTelegram ChannelType = "telegram"
)

// RuntimeConfig holds gateway operational settings loaded from config/runtime.yml.
type RuntimeConfig struct {
	GatewayPort            int    `yaml:"gateway_port"`
	LogLevel               string `yaml:"log_level"`
	ConfigReloadInterval   int    `yaml:"config_reload_interval"`
	StandoffDuration       string `yaml:"standoff_duration"`
	WorkspaceDir           string `yaml:"workspace_dir"`
	MaxHistoryTurns        int    `yaml:"max_history_turns"`
	MemorySummaryThreshold int    `yaml:"memory_summary_threshold"`
	AutoInjectUserName     bool   `yaml:"auto_inject_user_name"`
}

// ChannelsConfig holds channel-specific settings loaded from config/channels.yml.
type ChannelsConfig struct {
	Telegram TelegramConfig `yaml:"telegram"`
}

// TelegramConfig holds Telegram Bot API settings and the inbound allowlist.
type TelegramConfig struct {
	Token          string           `yaml:"token"`
	WebhookBaseURL string           `yaml:"webhook_base_url"`
	OwnerID        string           `yaml:"owner_id"`
	Allowlist      []AllowlistEntry `yaml:"allowlist"`
}

// AllowlistEntry is a single permitted sender entry loaded from channels.yml.
type AllowlistEntry struct {
	SenderID    string      `yaml:"sender_id"`
	ChannelType ChannelType `yaml:"channel_type"`
	Label       string      `yaml:"label"`
}

var envVarPattern = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}`)

// expandEnvVars replaces all ${VAR} references in data with the corresponding
// environment variable value. Returns an error naming the file and variable if
// any referenced variable is unset.
func expandEnvVars(path string, data []byte) ([]byte, error) {
	var expandErr error
	expanded := envVarPattern.ReplaceAllFunc(data, func(match []byte) []byte {
		if expandErr != nil {
			return match
		}
		name := string(envVarPattern.FindSubmatch(match)[1])
		val, ok := os.LookupEnv(name)
		if !ok {
			expandErr = fmt.Errorf("config %q references env var ${%s} which is not set", path, name)
			return match
		}
		return []byte(val)
	})
	if expandErr != nil {
		return nil, expandErr
	}
	return expanded, nil
}

// LoadRuntimeConfig reads path, substitutes ${ENV_VAR} references, and decodes
// the result into a RuntimeConfig using strict (known-fields-only) unmarshalling.
func LoadRuntimeConfig(path string) (*RuntimeConfig, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("cannot read runtime config %q: %w", path, err)
	}
	expanded, err := expandEnvVars(path, raw)
	if err != nil {
		return nil, err
	}
	dec := yaml.NewDecoder(bytes.NewReader(expanded))
	dec.KnownFields(true)
	var cfg RuntimeConfig
	if err := dec.Decode(&cfg); err != nil {
		return nil, fmt.Errorf("cannot parse runtime config %q: %w", path, err)
	}
	return &cfg, nil
}

// LoadChannelsConfig reads path, substitutes ${ENV_VAR} references, and decodes
// the result into a ChannelsConfig using strict (known-fields-only) unmarshalling.
func LoadChannelsConfig(path string) (*ChannelsConfig, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("cannot read channels config %q: %w", path, err)
	}
	expanded, err := expandEnvVars(path, raw)
	if err != nil {
		return nil, err
	}
	dec := yaml.NewDecoder(bytes.NewReader(expanded))
	dec.KnownFields(true)
	var cfg ChannelsConfig
	if err := dec.Decode(&cfg); err != nil {
		return nil, fmt.Errorf("cannot parse channels config %q: %w", path, err)
	}
	return &cfg, nil
}
