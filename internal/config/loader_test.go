package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeFile creates a temporary file with the given content and returns its path.
func writeFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatalf("failed to write temp file %s: %v", path, err)
	}
	return path
}

// --- LoadRuntimeConfig tests ---

func TestLoadRuntimeConfig_EnvVarSubstitution(t *testing.T) {
	t.Setenv("TEST_PORT", "9090")
	t.Setenv("TEST_LOG_LEVEL", "debug")
	t.Setenv("TEST_RELOAD", "30")

	dir := t.TempDir()
	path := writeFile(t, dir, "runtime.yml", `
gateway_port: ${TEST_PORT}
log_level: ${TEST_LOG_LEVEL}
config_reload_interval: ${TEST_RELOAD}
`)

	cfg, err := LoadRuntimeConfig(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.GatewayPort != 9090 {
		t.Errorf("gateway_port: got %d, want 9090", cfg.GatewayPort)
	}
	if cfg.LogLevel != "debug" {
		t.Errorf("log_level: got %q, want %q", cfg.LogLevel, "debug")
	}
	if cfg.ConfigReloadInterval != 30 {
		t.Errorf("config_reload_interval: got %d, want 30", cfg.ConfigReloadInterval)
	}
}

func TestLoadRuntimeConfig_MissingEnvVar(t *testing.T) {
	os.Unsetenv("MISSING_VAR")

	dir := t.TempDir()
	path := writeFile(t, dir, "runtime.yml", `
gateway_port: ${MISSING_VAR}
log_level: info
config_reload_interval: 10
`)

	_, err := LoadRuntimeConfig(path)
	if err == nil {
		t.Fatal("expected error for unset env var, got nil")
	}
	if !strings.Contains(err.Error(), "MISSING_VAR") {
		t.Errorf("error should name the missing var, got: %v", err)
	}
}

func TestLoadRuntimeConfig_UnknownField(t *testing.T) {
	dir := t.TempDir()
	path := writeFile(t, dir, "runtime.yml", `
gateway_port: 8080
log_level: info
config_reload_interval: 10
unknown_key: oops
`)

	_, err := LoadRuntimeConfig(path)
	if err == nil {
		t.Fatal("expected error for unknown field, got nil")
	}
}

func TestLoadRuntimeConfig_ValidConfig(t *testing.T) {
	dir := t.TempDir()
	path := writeFile(t, dir, "runtime.yml", `
gateway_port: 8080
log_level: info
config_reload_interval: 10
`)

	cfg, err := LoadRuntimeConfig(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.GatewayPort != 8080 {
		t.Errorf("gateway_port: got %d, want 8080", cfg.GatewayPort)
	}
	if cfg.LogLevel != "info" {
		t.Errorf("log_level: got %q, want %q", cfg.LogLevel, "info")
	}
	if cfg.ConfigReloadInterval != 10 {
		t.Errorf("config_reload_interval: got %d, want 10", cfg.ConfigReloadInterval)
	}
}

func TestLoadRuntimeConfig_FileNotFound(t *testing.T) {
	_, err := LoadRuntimeConfig("/nonexistent/path/runtime.yml")
	if err == nil {
		t.Fatal("expected error for missing file, got nil")
	}
}

// --- LoadChannelsConfig tests ---

func TestLoadChannelsConfig_EnvVarSubstitution(t *testing.T) {
	t.Setenv("TG_TOKEN", "bot123:ABC")
	t.Setenv("TG_WEBHOOK_URL", "https://example.com")

	dir := t.TempDir()
	path := writeFile(t, dir, "channels.yml", `
telegram:
  token: ${TG_TOKEN}
  webhook_base_url: ${TG_WEBHOOK_URL}
  allowlist: []
`)

	cfg, err := LoadChannelsConfig(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Telegram.Token != "bot123:ABC" {
		t.Errorf("token: got %q, want %q", cfg.Telegram.Token, "bot123:ABC")
	}
	if cfg.Telegram.WebhookBaseURL != "https://example.com" {
		t.Errorf("webhook_base_url: got %q, want %q", cfg.Telegram.WebhookBaseURL, "https://example.com")
	}
}

func TestLoadChannelsConfig_MissingEnvVar(t *testing.T) {
	os.Unsetenv("MISSING_TG_TOKEN")

	dir := t.TempDir()
	path := writeFile(t, dir, "channels.yml", `
telegram:
  token: ${MISSING_TG_TOKEN}
  webhook_base_url: https://example.com
  allowlist: []
`)

	_, err := LoadChannelsConfig(path)
	if err == nil {
		t.Fatal("expected error for unset env var, got nil")
	}
	if !strings.Contains(err.Error(), "MISSING_TG_TOKEN") {
		t.Errorf("error should name the missing var, got: %v", err)
	}
}

func TestLoadChannelsConfig_UnknownField(t *testing.T) {
	dir := t.TempDir()
	path := writeFile(t, dir, "channels.yml", `
telegram:
  token: tok
  webhook_base_url: https://example.com
  allowlist: []
  unknown_field: bad
`)

	_, err := LoadChannelsConfig(path)
	if err == nil {
		t.Fatal("expected error for unknown field, got nil")
	}
}

func TestLoadChannelsConfig_AllowlistEntries(t *testing.T) {
	dir := t.TempDir()
	path := writeFile(t, dir, "channels.yml", `
telegram:
  token: tok
  webhook_base_url: https://example.com
  allowlist:
    - sender_id: "111"
      channel_type: telegram
      label: owner
    - sender_id: "222"
      channel_type: telegram
      label: friend
`)

	cfg, err := LoadChannelsConfig(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(cfg.Telegram.Allowlist) != 2 {
		t.Fatalf("allowlist len: got %d, want 2", len(cfg.Telegram.Allowlist))
	}
	if cfg.Telegram.Allowlist[0].SenderID != "111" || cfg.Telegram.Allowlist[0].Label != "owner" {
		t.Errorf("first entry: got %+v", cfg.Telegram.Allowlist[0])
	}
	if cfg.Telegram.Allowlist[1].SenderID != "222" || cfg.Telegram.Allowlist[1].Label != "friend" {
		t.Errorf("second entry: got %+v", cfg.Telegram.Allowlist[1])
	}
}

func TestLoadChannelsConfig_MultipleEnvVarsMissingReportsFirst(t *testing.T) {
	os.Unsetenv("FIRST_MISSING")
	os.Unsetenv("SECOND_MISSING")

	dir := t.TempDir()
	path := writeFile(t, dir, "channels.yml", `
telegram:
  token: ${FIRST_MISSING}
  webhook_base_url: ${SECOND_MISSING}
  allowlist: []
`)

	_, err := LoadChannelsConfig(path)
	if err == nil {
		t.Fatal("expected error for unset env vars, got nil")
	}
	// The first missing var encountered should be named
	if !strings.Contains(err.Error(), "FIRST_MISSING") {
		t.Errorf("error should name the first missing var, got: %v", err)
	}
}

func TestLoadChannelsConfig_FileNotFound(t *testing.T) {
	_, err := LoadChannelsConfig("/nonexistent/path/channels.yml")
	if err == nil {
		t.Fatal("expected error for missing file, got nil")
	}
}

// --- RuntimeConfig.AutoInjectUserName tests ---

func TestLoadRuntimeConfig_AutoInjectUserName_True(t *testing.T) {
	dir := t.TempDir()
	path := writeFile(t, dir, "runtime.yml", `
gateway_port: 8080
log_level: info
config_reload_interval: 10
auto_inject_user_name: true
`)

	cfg, err := LoadRuntimeConfig(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !cfg.AutoInjectUserName {
		t.Errorf("auto_inject_user_name: got false, want true")
	}
}

func TestLoadRuntimeConfig_AutoInjectUserName_False(t *testing.T) {
	dir := t.TempDir()
	path := writeFile(t, dir, "runtime.yml", `
gateway_port: 8080
log_level: info
config_reload_interval: 10
auto_inject_user_name: false
`)

	cfg, err := LoadRuntimeConfig(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.AutoInjectUserName {
		t.Errorf("auto_inject_user_name: got true, want false")
	}
}

func TestLoadRuntimeConfig_AutoInjectUserName_Absent(t *testing.T) {
	dir := t.TempDir()
	path := writeFile(t, dir, "runtime.yml", `
gateway_port: 8080
log_level: info
config_reload_interval: 10
`)

	cfg, err := LoadRuntimeConfig(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.AutoInjectUserName {
		t.Errorf("auto_inject_user_name: got true, want false (zero value) when absent")
	}
}

// --- RuntimeConfig.MemorySummaryThreshold tests ---

func TestLoadRuntimeConfig_MemorySummaryThreshold_Explicit(t *testing.T) {
	dir := t.TempDir()
	path := writeFile(t, dir, "runtime.yml", `
gateway_port: 8080
log_level: info
config_reload_interval: 10
memory_summary_threshold: 15
`)

	cfg, err := LoadRuntimeConfig(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.MemorySummaryThreshold != 15 {
		t.Errorf("memory_summary_threshold: got %d, want 15", cfg.MemorySummaryThreshold)
	}
}

func TestLoadRuntimeConfig_MemorySummaryThreshold_Absent(t *testing.T) {
	dir := t.TempDir()
	path := writeFile(t, dir, "runtime.yml", `
gateway_port: 8080
log_level: info
config_reload_interval: 10
`)

	cfg, err := LoadRuntimeConfig(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.MemorySummaryThreshold != 0 {
		t.Errorf("memory_summary_threshold: got %d, want 0 when absent", cfg.MemorySummaryThreshold)
	}
}

// --- RuntimeConfig.StandoffDuration tests ---

func TestLoadRuntimeConfig_StandoffDuration_Parsed(t *testing.T) {
	dir := t.TempDir()
	path := writeFile(t, dir, "runtime.yml", `
gateway_port: 8080
log_level: info
config_reload_interval: 10
standoff_duration: "30m"
`)

	cfg, err := LoadRuntimeConfig(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.StandoffDuration != "30m" {
		t.Errorf("standoff_duration: got %q, want %q", cfg.StandoffDuration, "30m")
	}
}

func TestLoadRuntimeConfig_StandoffDuration_Absent(t *testing.T) {
	dir := t.TempDir()
	path := writeFile(t, dir, "runtime.yml", `
gateway_port: 8080
log_level: info
config_reload_interval: 10
`)

	cfg, err := LoadRuntimeConfig(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.StandoffDuration != "" {
		t.Errorf("standoff_duration: got %q, want empty string when absent", cfg.StandoffDuration)
	}
}

func TestLoadRuntimeConfig_StandoffDuration_EnvVarSubstitution(t *testing.T) {
	t.Setenv("STANDOFF", "2h30m")

	dir := t.TempDir()
	path := writeFile(t, dir, "runtime.yml", `
gateway_port: 8080
log_level: info
config_reload_interval: 10
standoff_duration: ${STANDOFF}
`)

	cfg, err := LoadRuntimeConfig(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.StandoffDuration != "2h30m" {
		t.Errorf("standoff_duration: got %q, want %q", cfg.StandoffDuration, "2h30m")
	}
}

// --- TelegramConfig.OwnerID tests ---

func TestLoadChannelsConfig_OwnerID_Parsed(t *testing.T) {
	dir := t.TempDir()
	path := writeFile(t, dir, "channels.yml", `
telegram:
  token: tok
  webhook_base_url: https://example.com
  owner_id: "111222333"
  allowlist: []
`)

	cfg, err := LoadChannelsConfig(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Telegram.OwnerID != "111222333" {
		t.Errorf("owner_id: got %q, want %q", cfg.Telegram.OwnerID, "111222333")
	}
}

func TestLoadChannelsConfig_OwnerID_Absent(t *testing.T) {
	dir := t.TempDir()
	path := writeFile(t, dir, "channels.yml", `
telegram:
  token: tok
  webhook_base_url: https://example.com
  allowlist: []
`)

	cfg, err := LoadChannelsConfig(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Telegram.OwnerID != "" {
		t.Errorf("owner_id: got %q, want empty string when absent", cfg.Telegram.OwnerID)
	}
}

func TestLoadChannelsConfig_OwnerID_EnvVarSubstitution(t *testing.T) {
	t.Setenv("TG_OWNER_ID", "123456789")

	dir := t.TempDir()
	path := writeFile(t, dir, "channels.yml", `
telegram:
  token: tok
  webhook_base_url: https://example.com
  owner_id: ${TG_OWNER_ID}
  allowlist: []
`)

	cfg, err := LoadChannelsConfig(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Telegram.OwnerID != "123456789" {
		t.Errorf("owner_id: got %q, want %q", cfg.Telegram.OwnerID, "123456789")
	}
}
