# Research: OpenObserve Log Monitoring

**Phase**: 0 — Outline & Research  
**Date**: 2026-04-12  
**Branch**: `002-openobserve-logging`

---

## 1. Log Shipper: Vector

**Decision**: Use [Vector](https://vector.dev) as the log shipper container.

**Rationale**: Vector reads container stdout via the Docker daemon socket, applies
lightweight transforms, and delivers JSON batches to OpenObserve's HTTP ingestion
endpoint. It is a single statically-linked binary packaged as a small Docker image
(`timberio/vector`), which aligns with the project's Article IV container design rules.
Its configuration is a single YAML file with no DSL learning curve. The `docker_logs`
source filters by container label (more stable than relying on auto-generated compose
container names). The `http` sink supports Basic Auth and JSON batching natively.

**Alternatives considered**:

- **Fluent Bit**: C-based, lightweight, also widely used. Config syntax is more verbose
  and less ergonomic than Vector's YAML. No decisive advantage for this use case.
  Rejected in favour of Vector's simpler config model.
- **Direct butler HTTP posting**: Butler would POST logs directly to OpenObserve's
  ingest API. Violates FR-002 (no changes to butler application code). Rejected.
- **Docker logging driver (e.g., Fluentd driver)**: Requires modifying the Docker daemon
  logging configuration on the host, breaking portability. Rejected.
- **Logstash**: JVM-based, heavy memory footprint (~512MB+). Disproportionate for a
  home-assistant log volume of ~100 entries/hour. Rejected.

---

## 2. OpenObserve Docker Image and Auth

**Decision**: `public.ecr.aws/zinclabs/openobserve:latest` on port `5080`.

**Rationale**: The official OSS image from AWS ECR Public. Port 5080 serves both the
web UI and the HTTP ingestion API. OpenObserve enforces authentication out of the box —
the UI redirects all unauthenticated requests to the login screen, satisfying FR-004
with zero additional configuration. Admin credentials are set via `ZO_ROOT_USER_EMAIL`
and `ZO_ROOT_USER_PASSWORD` environment variables on first start and are never stored
in compose files.

**Session behaviour**: OpenObserve issues a JWT on successful login. Sessions expire
after 1 hour of inactivity by default (configurable via `ZO_TOKEN_EXPIRE_INTERVAL`,
which defaults to 3600 seconds). This satisfies FR-007.

**Password strength**: OpenObserve enforces a minimum 8-character password. The operator
must choose a password of 8+ characters — documented in quickstart.md. This satisfies
FR-006.

**Alternatives considered**:

- Enterprise image (`o2cr.ai/openobserve/openobserve-enterprise`): Requires a license.
  Out of scope for a self-hosted home assistant.
- Self-hosted Elasticsearch + Kibana: Much heavier infrastructure. Rejected.
- Loki + Grafana: Two containers required for equivalent functionality. Acceptable
  alternative but introduces more moving parts. OpenObserve's single-container model
  is simpler for this use case.

---

## 3. Butler Log Filtering in Vector

**Decision**: Tag the `butler` Docker Compose service with a label
`haebee.service=butler` and configure Vector's `docker_logs` source to filter by
`label_include: { haebee.service: butler }`.

**Rationale**: Docker Compose generates container names with a project prefix and
replica suffix (e.g., `haebee-home-butler-butler-1`). This name is not stable across
environments (project name varies) and changes with compose v2 conventions. A
Docker label is stable and portable. Using a custom label namespace (`haebee.service`)
avoids collisions with standard Docker labels.

**Alternatives considered**:

- Filter by container name glob (`include_containers: ["*butler*"]`): Fragile — breaks
  if the project is renamed or multiple services have "butler" in their name.
- Filter by image name: Tied to the image tag, which changes. Rejected.

---

## 4. Cloudflare Tunnel Routing for OpenObserve UI

**Decision**: Add a dedicated subdomain route `observe.<tunnel-domain>` →
`http://openobserve:5080` in the Cloudflare Zero Trust dashboard ingress rules.

**Rationale**: OpenObserve serves a single-page application. Path-based routing
(`<tunnel-domain>/observe/...`) would require rewriting all SPA asset paths, which is
complex and fragile. A subdomain (e.g., `observe.haebee.yourdomain.com`) routes the
entire request cleanly to OpenObserve at the root path, with no rewriting needed. The
existing Cloudflare Tunnel token supports multiple ingress rules — no new tunnel
account is required.

**Alternatives considered**:

- Path-based routing (`/observe`): Avoids a new subdomain but requires nginx or a
  reverse proxy with path rewriting. Adds infrastructure complexity. Rejected.
- Separate Cloudflare Tunnel for OpenObserve: Unnecessary — a single tunnel supports
  multiple services via ingress rules. Rejected.

---

## 5. Vector → OpenObserve Ingestion Auth

**Decision**: Vector uses the same `OPENOBSERVE_ROOT_EMAIL` and
`OPENOBSERVE_ROOT_PASSWORD` credentials for ingestion (HTTP Basic Auth).

**Rationale**: OpenObserve's ingestion endpoint accepts the same credentials as the UI
login. For a single-operator home assistant, sharing credentials between the UI and
the ingestion pipeline is acceptable. A dedicated service account would require
additional OpenObserve user management that is out of scope for v1.

**Future improvement**: Create a dedicated OpenObserve ingestion user with write-only
permissions so that the Vector pipeline credentials cannot be used to access the UI.
Track as a follow-up after v1.

---

## 6. Named Volume for OpenObserve Data

**Decision**: Use a named Docker volume `openobserve_data` mounted at `/data` inside
the OpenObserve container.

**Rationale**: Named volumes survive `docker compose down` (unlike anonymous volumes)
and are portable between machines via volume backup tools. The constitution (Article IV)
mandates named volumes for all persistent data. Bind-mounting to a host path is
explicitly prohibited by Article IV.

---

## 7. New Environment Variables

The following variables are added to `.env` and `.env.template`:

| Variable | Purpose | Example |
|---|---|---|
| `OPENOBSERVE_ROOT_EMAIL` | Admin login email for OpenObserve UI | `admin@butler.local` |
| `OPENOBSERVE_ROOT_PASSWORD` | Admin password (min 8 chars) | `changeme-now!` |

These are passed to both the `openobserve` service (for first-run bootstrapping and UI
auth) and the `vector` service (for ingestion HTTP Basic Auth).
