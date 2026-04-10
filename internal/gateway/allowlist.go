package gateway

import (
	"context"
	"crypto/sha256"
	"io"
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/EdgeJay/haebee-home-butler/internal/config"
)

// defaultReloadInterval is used when no positive interval is provided to WatchFile.
const defaultReloadInterval = 10 * time.Second

// AllowlistEntry is a single permitted sender entry at runtime.
type AllowlistEntry struct {
	SenderID    string
	ChannelType string
	Label       string
}

// Allowlist holds the set of permitted senders, protected for concurrent reads.
type Allowlist struct {
	mu      sync.RWMutex
	entries map[string]AllowlistEntry // key: "<channelType>:<senderID>"
}

// NewAllowlist constructs an Allowlist populated from cfg.
func NewAllowlist(cfg *config.ChannelsConfig) *Allowlist {
	al := &Allowlist{
		entries: make(map[string]AllowlistEntry, len(cfg.Telegram.Allowlist)),
	}
	for _, e := range cfg.Telegram.Allowlist {
		key := e.ChannelType + ":" + e.SenderID
		al.entries[key] = AllowlistEntry{
			SenderID:    e.SenderID,
			ChannelType: e.ChannelType,
			Label:       e.Label,
		}
	}
	return al
}

// Contains reports whether senderID on channelType is in the allowlist.
func (al *Allowlist) Contains(senderID, channelType string) bool {
	al.mu.RLock()
	defer al.mu.RUnlock()
	_, ok := al.entries[channelType+":"+senderID]
	return ok
}

// Owner returns the allowlist entry whose Label is "owner", if one exists.
func (al *Allowlist) Owner() (AllowlistEntry, bool) {
	al.mu.RLock()
	defer al.mu.RUnlock()
	for _, e := range al.entries {
		if e.Label == "owner" {
			return e, true
		}
	}
	return AllowlistEntry{}, false
}

// swap atomically replaces the in-memory entries with the provided map.
func (al *Allowlist) swap(entries map[string]AllowlistEntry) {
	al.mu.Lock()
	defer al.mu.Unlock()
	al.entries = entries
}

// fileChecksum returns the SHA-256 digest of the file at path, or an error.
func fileChecksum(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return nil, err
	}
	return h.Sum(nil), nil
}

// buildEntries converts a slice of config.AllowlistEntry into the internal map format.
func buildEntries(src []config.AllowlistEntry) map[string]AllowlistEntry {
	m := make(map[string]AllowlistEntry, len(src))
	for _, e := range src {
		key := e.ChannelType + ":" + e.SenderID
		m[key] = AllowlistEntry{
			SenderID:    e.SenderID,
			ChannelType: e.ChannelType,
			Label:       e.Label,
		}
	}
	return m
}

// WatchFile starts a background goroutine that polls channelsPath on every
// interval tick. When the file's SHA-256 checksum changes, it reloads the
// allowlist atomically under the mutex (FR-010, SC-006).
//
// If interval is <= 0 the default of 10 s is used.
// The goroutine exits when ctx is cancelled.
func (al *Allowlist) WatchFile(ctx context.Context, channelsPath string, interval time.Duration, logger *slog.Logger) {
	const component = "gateway.Allowlist.WatchFile"

	if interval <= 0 {
		interval = defaultReloadInterval
	}

	lastSum, err := fileChecksum(channelsPath)
	if err != nil {
		logger.Warn("allowlist watcher: cannot read initial checksum; hot-reload disabled",
			slog.String("component", component),
			slog.String("path", channelsPath),
			slog.String("error", err.Error()),
		)
		return
	}

	ticker := time.NewTicker(interval)
	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				sum, err := fileChecksum(channelsPath)
				if err != nil {
					logger.Warn("allowlist watcher: cannot read file",
						slog.String("component", component),
						slog.String("path", channelsPath),
						slog.String("error", err.Error()),
					)
					continue
				}

				// No change — skip reload.
				if string(sum) == string(lastSum) {
					continue
				}

				cfg, err := config.LoadChannelsConfig(channelsPath)
				if err != nil {
					logger.Warn("allowlist watcher: cannot parse updated config; keeping current allowlist",
						slog.String("component", component),
						slog.String("path", channelsPath),
						slog.String("error", err.Error()),
					)
					continue
				}

				al.swap(buildEntries(cfg.Telegram.Allowlist))
				lastSum = sum

				logger.Info("allowlist reloaded from file",
					slog.String("component", component),
					slog.String("path", channelsPath),
					slog.Int("entries", len(cfg.Telegram.Allowlist)),
				)
			}
		}
	}()
}
