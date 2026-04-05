# Quickstart: Haebee Gateway

**Branch**: `001-gateway`
**Date**: 2026-04-05 (revised 2026-04-05 — webhook + Cloudflare Tunnel)

This guide covers getting the gateway running locally for development and running its
tests. The gateway receives Telegram messages via webhook delivered through Cloudflare
Tunnel — no public IP required on the host machine.

---

## Prerequisites

- Docker and Docker Compose installed
- Go 1.26+ installed (for local development without Docker)
- A Telegram bot token (from [@BotFather](https://t.me/botfather))
- A Cloudflare Tunnel token (from the Cloudflare Zero Trust dashboard), with a route
  mapping `<your-tunnel-domain>/webhook/telegram` → `http://butler:8080/webhook/telegram`
- A randomly generated webhook secret token (any secure random string, e.g.
  `openssl rand -hex 32`)

---

## 1. Clone and configure

```bash
git clone <repo-url> haebee-home-butler
cd haebee-home-butler
git checkout 001-gateway
```

Copy the example config files:

```bash
cp config/runtime.yml.example config/runtime.yml
cp config/channels.yml.example config/channels.yml
```

Set required environment variables (never put these in config files):

```bash
export TELEGRAM_BOT_TOKEN="your-bot-token-here"
export TELEGRAM_WEBHOOK_BASE_URL="https://haebee.yourdomain.com"
export TELEGRAM_WEBHOOK_SECRET="$(openssl rand -hex 32)"
export CLOUDFLARE_TUNNEL_TOKEN="your-cloudflare-tunnel-token-here"
```

Edit `config/channels.yml` to add your Telegram user ID to the allowlist:

```yaml
telegram:
  token: "${TELEGRAM_BOT_TOKEN}"
  webhook_base_url: "${TELEGRAM_WEBHOOK_BASE_URL}"
  webhook_secret: "${TELEGRAM_WEBHOOK_SECRET}"
  allowlist:
    - sender_id: "123456789"
      channel_type: telegram
      label: "owner"
```

---

## 2. Run tests (unit — no Docker, no Cloudflare Tunnel required)

```bash
go test ./...
```

Unit tests use `net/http/httptest` to simulate Telegram API calls and webhook pushes.
No real bot token, no real tunnel needed.

---

## 3. Run integration tests (Docker required, no real Cloudflare Tunnel needed)

```bash
make test-integration
```

Builds the test environment via Docker Compose, runs
`go test -tags=integration ./...`, then tears down. Integration tests simulate the
full webhook push path using an in-process HTTP test server.

---

## 4. Run locally (without Docker)

```bash
go run ./cmd/haebee
```

The gateway starts on the port in `config/runtime.yml` (default: 8080). On startup it
calls Telegram's `setWebhook` API to register the webhook URL. Ensure
`TELEGRAM_WEBHOOK_BASE_URL` points to a reachable URL — for local dev without a real
tunnel, use a temporary Cloudflare quick tunnel:

```bash
# In a separate terminal — no account needed for temporary tunnels:
cloudflared tunnel --url http://localhost:8080
# Copy the generated URL (e.g. https://random-words.trycloudflare.com)
export TELEGRAM_WEBHOOK_BASE_URL="https://random-words.trycloudflare.com"
```

Verify the gateway is healthy:

```bash
curl -s http://localhost:8080/health | jq .
```

Expected response includes `"webhook_registered": true`.

---

## 5. Run with Docker Compose (full stack with Cloudflare Tunnel)

```bash
make dev
```

This builds the Docker image and starts both `butler` and `cloudflared`. The tunnel
connects to Cloudflare's edge; Telegram is registered automatically at startup.

To stop and clean up:

```bash
make down
```

---

## 6. Verify message routing

With the gateway running and your Telegram user ID in the allowlist:

1. Open Telegram and find your bot
2. Send any text message
3. Check the gateway logs — you should see:
   - `"msg":"webhook received"` with `update_id`
   - `"msg":"secret token validated"`
   - `"msg":"inbound message parsed"` with your `user_id`
   - `"msg":"authentication passed"` with `session_id`
   - `"msg":"dispatched to agent loop"` (stub returns a canned response)
4. You should receive the stub response back in Telegram

To test the unauthenticated path, send a message from a Telegram account whose ID is
**not** in the allowlist. The gateway should:
- Log `"msg":"authentication failed — sender not in allowlist"`
- Reply to the unknown sender with a holding message
- Not log a dispatch event

To test the security validation, send a POST to `/webhook/telegram` with a wrong or
missing `X-Telegram-Bot-Api-Secret-Token`:

```bash
curl -s -X POST http://localhost:8080/webhook/telegram \
  -H "Content-Type: application/json" \
  -H "X-Telegram-Bot-Api-Secret-Token: wrong-secret" \
  -d '{"update_id": 1, "message": {"text": "test"}}'
# Expected: HTTP 401
```

---

## Key files

| File | Purpose |
|------|---------|
| [cmd/haebee/main.go](../../cmd/haebee/main.go) | Entry point — constructs and starts the gateway |
| [internal/gateway/gateway.go](../../internal/gateway/gateway.go) | Gateway struct wiring |
| [internal/gateway/router.go](../../internal/gateway/router.go) | Auth + dispatch pipeline |
| [internal/gateway/telegram/adapter.go](../../internal/gateway/telegram/adapter.go) | Telegram adapter — webhook registration |
| [internal/gateway/telegram/webhook.go](../../internal/gateway/telegram/webhook.go) | HTTP handler for POST /webhook/telegram |
| [internal/gateway/telegram/client.go](../../internal/gateway/telegram/client.go) | Telegram Bot API client (setWebhook, sendMessage) |
| [config/channels.yml](../../config/channels.yml) | Allowlist, token refs, webhook URL ref |
| [config/runtime.yml](../../config/runtime.yml) | Port, log level, reload interval |
| [Dockerfile](../../Dockerfile) | Multi-stage build |
| [docker-compose.yml](../../docker-compose.yml) | butler + cloudflared services |
