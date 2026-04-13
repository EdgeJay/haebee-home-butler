# haebee-home-butler

OpenClaw inspired implementation of "always-on" home assistant.

## Getting Started

### Prerequisites

- Docker and Docker Compose installed
- Go 1.26+ installed (for local development without Docker)
- A Telegram bot token (from [@BotFather](https://t.me/botfather))
- A Cloudflare Tunnel token (from the Cloudflare Zero Trust dashboard), with a route
  mapping `<your-tunnel-domain>` → `http://butler:8080`

### 1. Clone and configure

```bash
git clone <repo-url> haebee-home-butler
cd haebee-home-butler
```

Copy the example config files:

```bash
cp config/runtime.yml.example config/runtime.yml
cp config/channels.yml.example config/channels.yml
```

Set required environment variables in a `.env` file (never put these in config files):

```
TELEGRAM_BOT_TOKEN="your-bot-token-here"
TELEGRAM_WEBHOOK_BASE_URL="https://haebee.yourdomain.com"
CLOUDFLARE_TUNNEL_TOKEN="your-cloudflare-tunnel-token-here"
```

Edit `config/channels.yml` to add your Telegram user ID as value of `sender_id` to the allowlist:

```yaml
telegram:
  token: "${TELEGRAM_BOT_TOKEN}"
  webhook_base_url: "${TELEGRAM_WEBHOOK_BASE_URL}"
  allowlist:
    - sender_id: "123456789"
      channel_type: telegram
      label: "owner"
```

### 2. Run with Docker Compose (recommended)

```bash
make dev
```

This builds the Docker image and starts both `butler` and `cloudflared`. The tunnel
connects to Cloudflare's edge; Telegram is registered automatically at startup.

To stop and clean up:

```bash
make dev-down
```

### 3. Run locally (without Docker)

```bash
go run ./cmd/haebee
```

The gateway starts on the port in `config/runtime.yml` (default: 8080). For local dev
without a real tunnel, use a temporary Cloudflare quick tunnel:

```bash
# In a separate terminal — no account needed for temporary tunnels:
cloudflared tunnel --url http://localhost:8080
```

Copy the generated URL and update value of the `TELEGRAM_WEBHOOK_BASE_URL` var in `.env` file:
TELEGRAM_WEBHOOK_BASE_URL="https://random-words.trycloudflare.com"

Verify the gateway is healthy:

```bash
curl -s https://random-words.trycloudflare.com/health | jq .
```

### 4. Run tests

Unit tests (no Docker required):

```bash
go test ./...
```

Integration tests:

```bash
make test-integration
```

### 5. Monitoring

The Docker Compose stack includes OpenObserve for log storage and a web UI, and Vector
for shipping butler's structured logs into it.

- **Local**: `http://localhost:5080`
- **Remote**: `https://observe.<your-tunnel-domain>`

Log in with the `OPENOBSERVE_ROOT_EMAIL` and `OPENOBSERVE_ROOT_PASSWORD` credentials
from your `.env`. Butler's structured log entries appear in the **Logs** explorer under
the `butler` stream within seconds of activity.

For setup details and query examples see
[`specs/002-openobserve-logging/quickstart.md`](specs/002-openobserve-logging/quickstart.md).
