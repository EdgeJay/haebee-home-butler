# Quickstart: OpenObserve Log Monitoring

**Branch**: `002-openobserve-logging`  
**Date**: 2026-04-12

This guide covers adding OpenObserve and Vector to the existing butler + Cloudflared
Docker stack, then verifying that butler's structured JSON logs appear in the
OpenObserve web UI.

---

## Prerequisites

- The `001-gateway` stack already running (`make dev` works)
- Docker and Docker Compose installed
- Access to the Cloudflare Zero Trust dashboard (to add a new tunnel ingress rule)
- A valid email address and a password of **at least 8 characters** for the OpenObserve
  admin account

---

## 1. Add OpenObserve credentials to `.env`

Open `.env` and add:

```
OPENOBSERVE_ROOT_EMAIL="admin@butler.local"
OPENOBSERVE_ROOT_PASSWORD="your-strong-password-here"
```

Rules:
- `OPENOBSERVE_ROOT_PASSWORD` must be **at least 8 characters**.
- Do not reuse the Telegram bot token or Cloudflare tunnel token as the password.
- These credentials are used for both the web UI login and Vector's ingestion auth.

---

## 2. Add a Cloudflare Tunnel ingress rule for OpenObserve

In the [Cloudflare Zero Trust dashboard](https://one.dash.cloudflare.com):

1. Navigate to **Access → Tunnels** and select your tunnel.
2. Open the **Public Hostname** tab.
3. Add a new public hostname:
   - **Subdomain**: `observe`
   - **Domain**: `<your-tunnel-domain>` (e.g., `haebee.yourdomain.com`)
   - **Service**: `HTTP`, `openobserve:5080`
4. Save.

The OpenObserve UI will be available at `https://observe.<your-tunnel-domain>` once the
stack is running.

---

## 3. Start the full stack

```bash
make dev
```

This starts butler, Cloudflared, OpenObserve, and Vector. On first run, OpenObserve
bootstraps its database using `OPENOBSERVE_ROOT_EMAIL` and `OPENOBSERVE_ROOT_PASSWORD`.

To verify all services are up:

```bash
docker compose -f docker-compose.dev.yml ps
```

All four services should show `running` or `healthy`.

---

## 4. Log in to OpenObserve

Open `http://localhost:5080` (local) or `https://observe.<your-tunnel-domain>` (remote).

You will be presented with a login screen. Enter the email and password you added to
`.env`. After successful login you will land on the OpenObserve home page.

**If login is refused**: Double-check `OPENOBSERVE_ROOT_EMAIL` and
`OPENOBSERVE_ROOT_PASSWORD` in `.env` — they must match exactly what was set on first
start. If you need to reset credentials, stop the stack, delete the `openobserve_data`
volume, and restart (this will erase all stored logs).

---

## 5. Verify butler logs are arriving

1. In the OpenObserve UI, click **Logs** in the left navigation.
2. Select stream **`butler`** from the stream dropdown.
3. Set the time range to **Last 15 minutes**.
4. Click **Run Query**.

You should see log entries from butler with structured fields (`time`, `level`, `msg`,
and any context fields). If the stream does not yet exist, send a message to your
Telegram bot to generate some log activity, then wait up to 30 seconds.

---

## 6. Try a filtered query

In the Logs explorer, add a filter:

- Field: `level` — Operator: `=` — Value: `ERROR`

Only error-level entries will be returned. To see info-level entries, change to
`level = INFO`.

To search by session context, filter on `session_id` or `user_id`.

---

## Key files

| File | Purpose |
|------|---------|
| `docker-compose.yml` | Production stack — adds `openobserve` and `vector` services |
| `docker-compose.dev.yml` | Dev stack — same additions |
| `config/vector.yml` | Vector log pipeline configuration |
| `.env.template` | Updated to include `OPENOBSERVE_ROOT_EMAIL` and `OPENOBSERVE_ROOT_PASSWORD` |
