# ── Stage 1: Builder ─────────────────────────────────────────────────────────
# Use the build platform so the builder tools run natively even when
# cross-compiling for a different target architecture.
FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS builder

# CA certificates are required by the runtime image for outbound HTTPS calls
# (Telegram Bot API).  Install them here so we can copy the bundle later.
# busybox-static provides a statically-linked BusyBox binary; we copy it as
# /usr/bin/wget so the Docker Compose healthcheck can run wget inside scratch.
RUN apk add --no-cache ca-certificates busybox-static

# Create the non-root user that will own the process in the runtime image.
# The /etc/passwd and /etc/group entries are copied to the scratch image below.
RUN adduser -D -u 1000 -h /app -s /sbin/nologin haebee

WORKDIR /build

# Download dependencies before copying source so that this layer is cached
# as long as go.mod / go.sum are unchanged.
COPY go.mod go.sum ./
RUN go mod download

COPY . .

# Cross-compile a fully static binary for the target platform.
# TARGETOS / TARGETARCH are injected by Docker BuildKit when --platform is used.
ARG TARGETOS=linux
ARG TARGETARCH=amd64

RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -ldflags="-s -w" -o haebee ./cmd/haebee

# ── Stage 2: Runtime (scratch) ────────────────────────────────────────────────
FROM scratch

# CA certificate bundle for outbound HTTPS (Telegram Bot API).
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/

# User/group database so the non-root USER directive resolves correctly.
COPY --from=builder /etc/passwd /etc/passwd
COPY --from=builder /etc/group /etc/group

# Static wget (BusyBox) for the Docker Compose healthcheck.
# BusyBox dispatches by argv[0], so naming the file "wget" runs the wget applet.
COPY --from=builder /bin/busybox.static /usr/bin/wget

# Static binary.
COPY --from=builder /build/haebee /app/haebee

# Default workspace assets baked into the image.
# config/ is intentionally omitted — runtime.yml and channels.yml must be
# mounted at /app/config/ at runtime (they contain secret env-var refs).
COPY --from=builder /build/workspace/ /app/workspace/

# Run as the non-root haebee user (uid 1000).
USER haebee

WORKDIR /app

ENTRYPOINT ["/app/haebee"]
