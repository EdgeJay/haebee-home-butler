package gateway

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/EdgeJay/haebee-home-butler/internal/config"
	"github.com/EdgeJay/haebee-home-butler/internal/users"
)

// Config holds the operational parameters for the Gateway.
type Config struct {
	// Port is the TCP port the HTTP server listens on.
	Port int

	// WorkspaceUsersDir is the path to the directory containing USER_<platform>_<sender_id>.md files
	// (typically "workspace/users").
	WorkspaceUsersDir string

	// Channels holds the channel-specific configuration, including the allowlist.
	Channels *config.ChannelsConfig

	// ChannelsConfigPath is the filesystem path to channels.yml.
	// When non-empty, the gateway starts an allowlist hot-reload watcher that
	// polls this file on every ReloadInterval and swaps the in-memory allowlist
	// when the file changes (FR-010, SC-006).
	ChannelsConfigPath string

	// ReloadInterval controls how often the allowlist watcher polls channels.yml.
	// Values <= 0 fall back to the 10 s default inside WatchFile.
	ReloadInterval time.Duration

	// StandoffDuration is the minimum time between owner alerts for the same
	// unauthorised sender. Parsed from runtime.yml standoff_duration. Zero means
	// no standoff (alert on every message).
	StandoffDuration time.Duration
}

// Gateway wires the HTTP server, channel adapters, and the authentication router together.
type Gateway struct {
	cfg        Config
	logger     *slog.Logger
	loop       AgentLoop
	adapters   map[config.ChannelType]ChannelAdapter // keyed by ChannelType()
	httpServer *Server
	incoming   chan InboundMessage
	router     *Router
	allowlist  *Allowlist
}

// New constructs a Gateway with the given configuration, logger, and agent loop.
// It initialises the allowlist, session store, user profile resolver, and router.
func New(cfg Config, logger *slog.Logger, loop AgentLoop) *Gateway {
	allowlist := NewAllowlist(cfg.Channels)
	sessions := NewSessionStore()
	pendingStore := NewPendingStore()
	missingProfiles := NewMissingProfileStore()
	resolver := users.NewResolver(cfg.WorkspaceUsersDir, logger)
	router := NewRouter(
		allowlist,
		sessions,
		resolver,
		loop,
		pendingStore,
		missingProfiles,
		map[config.ChannelType]string{
			config.ChannelTelegram: cfg.Channels.Telegram.OwnerID,
		},
		cfg.StandoffDuration,
		cfg.WorkspaceUsersDir,
		logger)

	addr := fmt.Sprintf(":%d", cfg.Port)
	return &Gateway{
		cfg:        cfg,
		logger:     logger,
		loop:       loop,
		adapters:   make(map[config.ChannelType]ChannelAdapter),
		httpServer: newServer(addr, logger),
		incoming:   make(chan InboundMessage, 64),
		router:     router,
		allowlist:  allowlist,
	}
}

// RegisterAdapter adds a ChannelAdapter to the gateway. Adapters must be registered
// before Run is called. Calling RegisterAdapter after Run has started is not safe.
func (g *Gateway) RegisterAdapter(a ChannelAdapter) {
	g.adapters[a.ChannelType()] = a
}

// Run starts the gateway: registers adapter routes on the HTTP server, starts the
// HTTP server, and starts each adapter. It blocks until ctx is cancelled or a fatal
// error occurs. Returns a non-nil error if the HTTP server or an adapter fails to start.
func (g *Gateway) Run(ctx context.Context) error {
	const component = "gateway.Gateway"

	// Register each adapter's HTTP routes on the shared server mux.
	for _, a := range g.adapters {
		g.httpServer.registerAdapterRoutes(a, g.incoming)
	}

	// Register the /health endpoint (no auth required per health-api.md contract).
	g.httpServer.registerHandler("GET /health", newHealthHandler(g.adapters))

	// Start the allowlist hot-reload watcher when a config path is provided (FR-010, SC-006).
	if g.cfg.ChannelsConfigPath != "" {
		g.allowlist.WatchFile(ctx, g.cfg.ChannelsConfigPath, g.cfg.ReloadInterval, g.logger)
	}

	// Start the HTTP server; srvErrCh receives any unexpected listen error.
	srvErrCh := g.httpServer.start()

	// Start each adapter in its own goroutine.
	var adapterWg sync.WaitGroup
	adapterErrCh := make(chan error, len(g.adapters))
	for _, a := range g.adapters {
		adapterWg.Add(1)
		go func(a ChannelAdapter) {
			defer adapterWg.Done()
			if err := a.Start(ctx); err != nil {
				g.logger.Error("adapter start failed",
					slog.String("component", component),
					slog.String("channel_type", a.ChannelType().String()),
					slog.String("error", err.Error()),
				)
				adapterErrCh <- err
			}
		}(a)
	}

	// Message dispatch loop: pull from the shared incoming channel and route each message.
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case msg, ok := <-g.incoming:
				if !ok {
					return
				}
				a, found := g.adapters[msg.ChannelType]
				if !found {
					g.logger.Warn("no adapter found for channel type",
						slog.String("component", component),
						slog.String("channel_type", msg.ChannelType.String()),
					)
					continue
				}
				go g.router.Route(ctx, msg, a)
			}
		}
	}()

	// Block until context cancellation, a fatal server error, or an adapter startup failure.
	var runErr error
	select {
	case <-ctx.Done():
		g.logger.Info("context cancelled; initiating shutdown",
			slog.String("component", component),
		)
	case err := <-srvErrCh:
		if err != nil {
			runErr = fmt.Errorf("HTTP server error: %w", err)
		}
	case err := <-adapterErrCh:
		if err != nil {
			runErr = fmt.Errorf("adapter error: %w", err)
		}
	}

	// Graceful HTTP server shutdown.
	g.httpServer.shutdown()

	adapterWg.Wait()
	return runErr
}
