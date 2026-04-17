package gateway

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/EdgeJay/haebee-home-butler/internal/config"
)

// HealthDetailer is an optional interface that adapters may implement to surface
// richer health information beyond the binary Healthy() result. The /health
// handler type-asserts each registered adapter against this interface and
// includes the detail in the response when available.
type HealthDetailer interface {
	HealthDetail() AdapterHealthDetail
}

// AdapterHealthDetail carries optional detail fields for the /health response.
// Fields with zero values are omitted from the JSON output.
type AdapterHealthDetail struct {
	// RegisteredAt is the time the webhook was successfully registered.
	// Included as "webhook_registered_at" when non-zero.
	RegisteredAt time.Time
	// Err is a human-readable error description when the adapter is unhealthy.
	// Included as "error" when non-empty. Must not contain secrets.
	Err string
}

// serviceStatus is the per-service object inside the "services" map.
type serviceStatus struct {
	Status              string `json:"status"`
	WebhookRegistered   bool   `json:"webhook_registered"`
	WebhookRegisteredAt string `json:"webhook_registered_at,omitempty"`
	Error               string `json:"error,omitempty"`
}

// healthResponse is the top-level JSON body returned by GET /health.
type healthResponse struct {
	Status    string                               `json:"status"`
	Timestamp string                               `json:"timestamp"`
	Services  map[config.ChannelType]serviceStatus `json:"services"`
}

// healthHandler serves GET /health. It reads cached adapter state via Healthy()
// and (when available) HealthDetail() — no network calls are made.
type healthHandler struct {
	adapters map[config.ChannelType]ChannelAdapter
}

// newHealthHandler returns an http.Handler that reports the health of all
// registered adapters according to the contracts/health-api.md schema.
func newHealthHandler(adapters map[config.ChannelType]ChannelAdapter) http.Handler {
	return &healthHandler{adapters: adapters}
}

func (h *healthHandler) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	allOK := true
	services := make(map[config.ChannelType]serviceStatus, len(h.adapters))

	for channelType, a := range h.adapters {
		healthy := a.Healthy()
		if !healthy {
			allOK = false
		}

		svc := serviceStatus{
			WebhookRegistered: healthy,
		}
		if healthy {
			svc.Status = "ok"
		} else {
			svc.Status = "error"
		}

		// Optionally enrich with adapter-specific detail (no network call).
		if d, ok := a.(HealthDetailer); ok {
			detail := d.HealthDetail()
			if !detail.RegisteredAt.IsZero() {
				svc.WebhookRegisteredAt = detail.RegisteredAt.UTC().Format(time.RFC3339)
			}
			if detail.Err != "" {
				svc.Error = detail.Err
			}
		}

		services[channelType] = svc
	}

	overallStatus := "ok"
	if !allOK {
		overallStatus = "degraded"
	}

	resp := healthResponse{
		Status:    overallStatus,
		Timestamp: time.Now().UTC().Format(time.RFC3339),
		Services:  services,
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(resp)
}
