package gateway

import (
	"context"
	"log/slog"
	"net/http"
	"time"
)

// Server manages the HTTP mux and server lifecycle, including graceful shutdown.
// It is the single point of route registration for the gateway.
type Server struct {
	mux    *http.ServeMux
	srv    *http.Server
	logger *slog.Logger
}

// newServer constructs a Server that will listen on addr.
func newServer(addr string, logger *slog.Logger) *Server {
	mux := http.NewServeMux()
	svr := &Server{
		mux: mux,
		srv: &http.Server{
			Addr:    addr,
			Handler: mux,
		},
		logger: logger,
	}
	svr.registerHandler("GET /health", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("{\"status\":\"ok\"}"))
	}))
	return svr
}

// registerAdapterRoutes calls RegisterRoutes on a to attach its HTTP handlers
// to the server mux, wiring inbound messages to the provided channel.
func (s *Server) registerAdapterRoutes(a ChannelAdapter, incoming chan<- InboundMessage) {
	a.RegisterRoutes(s.mux, incoming)
}

// registerHandler registers h at pattern on the server mux.
// Used to attach the /health handler (and any future handlers).
func (s *Server) registerHandler(pattern string, h http.Handler) {
	s.mux.Handle(pattern, h)
}

// start begins accepting connections in a goroutine and returns a channel that
// receives a non-nil error on unexpected server failure. The channel is closed
// when the server exits normally (i.e. after Shutdown is called).
func (s *Server) start() <-chan error {
	const component = "gateway.Server"
	errCh := make(chan error, 1)
	go func() {
		s.logger.Info("HTTP server starting",
			slog.String("component", component),
			slog.String("addr", s.srv.Addr),
		)
		if err := s.srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errCh <- err
		}
		close(errCh)
	}()
	return errCh
}

// shutdown gracefully stops the server, waiting up to 5 seconds for in-flight
// requests to complete before forcibly closing connections.
func (s *Server) shutdown() {
	const component = "gateway.Server"
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.srv.Shutdown(ctx); err != nil {
		s.logger.Error("HTTP server shutdown error",
			slog.String("component", component),
			slog.String("error", err.Error()),
		)
	}
}
