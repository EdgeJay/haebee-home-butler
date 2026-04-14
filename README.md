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

## TODO

Items to be addressed in future tasks.

### Security hardening

Security hardening measures as suggested by Claude.

#### High impact / low effort

- [x] 1. Pin Docker image versions — cloudflare/cloudflared:latest, timberio/vector:latest-alpine, and public.ecr.aws/zinclabs/openobserve:latest all use floating tags. A bad upstream update could break or compromise your stack. Pin to specific digest or version tags.
- [ ] 2. Run containers as non-root — Add user: "nobody" (or a specific UID) to each service. If a container is compromised, the attacker gets a low-privilege shell rather than root inside the container.
- [ ] 3. Drop Linux capabilities and prevent privilege escalation:

```
  security_opt:
    - no-new-privileges:true
  cap_drop:
    - ALL
```

- [ ] 4. Resource limits — Prevent a single misbehaving container from starving others or acting as a DoS vector:

```
  deploy:
    resources:
      limits:
        memory: 256m
        cpus: "0.5"
```

#### Medium impact

- [ ] 5. Rate limiting on the butler webhook endpoint — Even with the allowlist, implement per-sender rate limiting in Go to cap how many requests can be processed per time window. Protects against a compromised Telegram account in your allowlist.
- [ ] 6. Validate Telegram IP ranges — Telegram publishes the IP ranges their servers use to send webhooks. You can verify the request source IP against these ranges as an additional check before even inspecting the secret token header.
- [ ] 7. Read-only filesystems where possible:

```
  read_only: true
  tmpfs:
    - /tmp
```

  The butler service needs write access for Air's rebuild, so this applies mainly to cloudflared and vector.
- [ ] 8. OpenObserve credentials — Ensure the OPENOBSERVE_ROOT_EMAIL/PASSWORD are strong and not reused. Consider creating a separate, lower-privilege ingestion-only account for Vector rather than using root credentials.

#### Lower priority but worth noting

- [x] 9. Sanitize log output — Ensure the butler service never logs raw Telegram message content that could contain sensitive user data. Log metadata (sender ID, command type) rather than message body.
- [x] 10. .env hygiene — Confirm .env is in .gitignore and consider using docker secret or a secrets manager (e.g., Doppler, Vault) rather than a flat .env file, especially if this ever moves to a shared host.
- [ ] 11. Alerts in OpenObserve — Beyond passive monitoring, set up active alerts for patterns like repeated auth failures, unexpected high request volume, or container restarts.
