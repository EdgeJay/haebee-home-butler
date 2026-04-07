package gateway

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/EdgeJay/haebee-home-butler/internal/config"
	"github.com/EdgeJay/haebee-home-butler/internal/users"
)

// Config holds the operational parameters for the Gateway.
type Config struct {
	// Port is the TCP port the HTTP server listens on.
	Port int

	// WorkspaceUsersDir is the path to the directory containing USER_<id>.md files
	// (typically "workspace/users").
	WorkspaceUsersDir string

	// Channels holds the channel-specific configuration, including the allowlist.
	Channels *config.ChannelsConfig
}

// Gateway wires the HTTP server, channel adapters, and the authentication router together.
type Gateway struct {
	cfg      Config
	logger   *slog.Logger
	loop     AgentLoop
	adapters map[string]ChannelAdapter // keyed by ChannelType()
	mux      *http.ServeMux
	incoming chan InboundMessage
	router   *Router
}

// New constructs a Gateway with the given configuration, logger, and agent loop.
// It initialises the allowlist, session store, user profile resolver, and router.
func New(cfg Config, logger *slog.Logger, loop AgentLoop) *Gateway {
	allowlist := NewAllowlist(cfg.Channels)
	sessions := NewSessionStore()
	resolver := users.NewResolver(cfg.WorkspaceUsersDir, logger)
	router := NewRouter(allowlist, sessions, resolver, loop, logger)

	return &Gateway{
		cfg:      cfg,
		logger:   logger,
		loop:     loop,
		adapters: make(map[string]ChannelAdapter),
		mux:      http.NewServeMux(),
		incoming: make(chan InboundMessage, 64),
		router:   router,
	}
}

// RegisterAdapter adds a ChannelAdapter to the gateway. Adapters must be registered
// before Run is called. Calling RegisterAdapter after Run has started is not safe.
func (g *Gateway) RegisterAdapter(a ChannelAdapter) {
	g.adapters[a.ChannelType()] = a
}

// Run starts the gateway: registers adapter routes on the mux, starts the HTTP server,
// and starts each adapter. It blocks until ctx is cancelled or a fatal error occurs.
// Returns a non-nil error if the HTTP server or an adapter fails to start.
func (g *Gateway) Run(ctx context.Context) error {
	const component = "gateway.Gateway"

	// Register each adapter's HTTP routes on the shared mux.
	for _, a := range g.adapters {
		a.RegisterRoutes(g.mux, g.incoming)
	}

	// Build and start the HTTP server.
	addr := fmt.Sprintf(":%d", g.cfg.Port)
	srv := &http.Server{
		Addr:    addr,
		Handler: g.mux,
	}

	srvErrCh := make(chan error, 1)
	go func() {
		g.logger.Info("HTTP server starting",
			slog.String("component", component),
			slog.String("addr", addr),
		)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			srvErrCh <- err
		}
		close(srvErrCh)
	}()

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
					slog.String("channel_type", a.ChannelType()),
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
						slog.String("channel_type", msg.ChannelType),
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
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		g.logger.Error("HTTP server shutdown error",
			slog.String("component", component),
			slog.String("error", err.Error()),
		)
	}

	adapterWg.Wait()
	return runErr
}
