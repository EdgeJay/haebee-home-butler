# Tasks: OpenObserve Log Monitoring

**Input**: Design documents from `/specs/002-openobserve-logging/`  
**Prerequisites**: plan.md ✅, spec.md ✅, research.md ✅, data-model.md ✅, contracts/ ✅, quickstart.md ✅

**Nature of work**: Pure infrastructure addition — no Go source code changes. All tasks
are Docker Compose service definitions, one Vector YAML config file, and operator
verification steps. Tests are not applicable (no Go code paths to exercise via `go test`).

## Format: `[ID] [P?] [Story?] Description`

- **[P]**: Can run in parallel (different files, no shared dependencies)
- **[Story]**: Maps to user story from spec.md (US1–US4)

---

## Phase 1: Setup

**Purpose**: Shared prerequisites that every subsequent task depends on.

- [x] T001 Update `.env.template` to add `OPENOBSERVE_ROOT_EMAIL` and `OPENOBSERVE_ROOT_PASSWORD` placeholder entries
- [x] T002 [P] Add `haebee.service: "butler"` Docker label to `butler` service in `docker-compose.yml`
- [x] T003 [P] Add `haebee.service: "butler"` Docker label to `butler` service in `docker-compose.dev.yml`

**Checkpoint**: `.env.template` documents the two new required credentials; butler containers in both compose files carry the label Vector will filter on.

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Core infrastructure that must exist before any user story can be verified.

**⚠️ CRITICAL**: No user story verification can begin until this phase is complete.

- [x] T004 [P] Add `openobserve_data:` entry to the top-level `volumes:` block in `docker-compose.yml`
- [x] T005 [P] Add `openobserve_data:` entry to the top-level `volumes:` block in `docker-compose.dev.yml`
- [x] T006 Create `config/vector.yml` with the full three-stage pipeline: `docker_logs` source filtered by label `haebee.service: butler` → `remap` transform that parses `.message` as JSON and promotes all fields to the event root (with `_parse_error: true` fallback on parse failure) → `http` sink POSTing to `http://openobserve:5080/api/default/butler/_json` using Basic Auth via `${OPENOBSERVE_ROOT_EMAIL}` / `${OPENOBSERVE_ROOT_PASSWORD}`, batch of 100 events or 10-second timeout, 60-second retry

**Checkpoint**: Named volume declared, Vector pipeline config file exists and is syntactically valid — run `docker run --rm -e "OPENOBSERVE_ROOT_EMAIL=root@example.com" -e "OPENOBSERVE_ROOT_PASSWORD=password" -v $(pwd)/config/vector.yml:/etc/vector/vector.yml -v /var/run/docker.sock:/var/run/docker.sock timberio/vector:latest-alpine validate /etc/vector/vector.yml` to confirm.

---

## Phase 3: User Story 1 — Authenticate Before Accessing Logs (Priority: P1) 🎯 MVP

**Goal**: OpenObserve UI enforces login — unauthenticated requests see only a login screen, never log data.

**Independent Test**: With the stack running, open `http://localhost:5080` in a fresh browser session without any prior login. The response must be a login page. No log data, no API payload containing logs, must be visible before credentials are entered.

### Implementation

- [ ] T007 [P] [US1] Add `openobserve` service to `docker-compose.yml` with: image `public.ecr.aws/zinclabs/openobserve:latest`; environment `ZO_ROOT_USER_EMAIL=${OPENOBSERVE_ROOT_EMAIL}`, `ZO_ROOT_USER_PASSWORD=${OPENOBSERVE_ROOT_PASSWORD}`, `ZO_DATA_DIR=/data`; volume `openobserve_data:/data`; port `5080:5080`; `restart: unless-stopped`; network `internal`; depends on `butler` being healthy
- [ ] T008 [P] [US1] Add `openobserve` service to `docker-compose.dev.yml` with the same configuration as T007
- [ ] T009 [US1] Run `make dev`, wait for all services to reach running state, then verify the authentication gate: `curl -s -o /dev/null -w "%{http_code}" http://localhost:5080/` must return `200` with a login page (HTML containing a login form) and `curl -s http://localhost:5080/api/default/butler/_search` must return `401` or redirect — not a log payload. Document the observed responses.

**Checkpoint**: US1 fully functional — OpenObserve is running and enforces authentication before any content is accessible. No other user story depends on US1's specific login behaviour; they only require OpenObserve to be up.

---

## Phase 4: User Story 2 — View Live and Historical Butler Logs (Priority: P2)

**Goal**: Authenticated operator can see butler's structured log entries — live and historical — in the OpenObserve Logs explorer.

**Independent Test**: Authenticate in OpenObserve, open the Logs explorer, select stream `butler`, set time range to last 15 minutes, run query. Butler log entries must appear with `time`, `level`, and `msg` fields visible. At least one entry must arrive within 30 seconds of butler receiving a Telegram webhook.

### Implementation

- [ ] T010 [P] [US2] Add `vector` service to `docker-compose.yml` with: image `timberio/vector:latest-alpine`; volume mounts `/var/run/docker.sock:/var/run/docker.sock:ro` and `./config/vector.yml:/etc/vector/vector.yml:ro`; environment `OPENOBSERVE_ROOT_EMAIL=${OPENOBSERVE_ROOT_EMAIL}`, `OPENOBSERVE_ROOT_PASSWORD=${OPENOBSERVE_ROOT_PASSWORD}`; `restart: unless-stopped`; depends on `openobserve`; network `internal`
- [ ] T011 [P] [US2] Add `vector` service to `docker-compose.dev.yml` with the same configuration as T010
- [ ] T012 [US2] Run `make dev` (full four-service stack), authenticate in OpenObserve, trigger butler log activity (send a Telegram message to the bot), wait up to 30 seconds, then verify the `butler` stream exists in OpenObserve Logs explorer and contains entries with all three required fields: `time`, `level`, and `msg`

**Checkpoint**: US2 fully functional — butler log entries flow from stdout through Vector into OpenObserve and are visible to an authenticated operator.

---

## Phase 5: User Story 3 — Filter and Query Logs by Structured Fields (Priority: P3)

**Goal**: Every structured field butler emits is queryable as an individual field in OpenObserve — not collapsed into a single text blob.

**Independent Test**: In the OpenObserve Logs explorer, add a filter `level = INFO` and confirm only INFO entries are shown. Add a second filter on `session_id` (using a real value from a recent entry) and confirm only the matching entry appears. Structured field filtering confirms the Vector remap transform correctly promoted JSON fields to the event root.

### Implementation

- [ ] T013 [US3] Review `config/vector.yml` remap transform: confirm the VRL source merges all parsed JSON fields into the event root using `merge(., parsed)` so that `level`, `msg`, `session_id`, `user_id`, `update_id`, and `component` all appear as top-level fields in OpenObserve — not nested under a `message` key. Adjust the remap source if any field nesting is observed in Phase 4 verification.
- [ ] T014 [US3] With the stack running and log entries present, apply the following filters in OpenObserve Logs explorer and record that each produces correct results: (a) `level = INFO` → only INFO entries; (b) `level = ERROR` → only ERROR entries (may be empty if no errors occurred — generate one by sending a malformed webhook); (c) keyword search on a known `msg` string → only matching entries

**Checkpoint**: US3 fully functional — all butler structured fields are individually queryable; the Vector pipeline preserves field fidelity end-to-end.

---

## Phase 6: User Story 4 — Monitor Logs Remotely via Cloudflare Tunnel (Priority: P4)

**Goal**: OpenObserve web UI is reachable and fully functional at `https://observe.<tunnel-domain>` from any external device, with the authentication gate applied equally to tunnel-accessed requests.

**Independent Test**: From a device on a different network (or with local hosts bypassed), open `https://observe.<tunnel-domain>` without a prior session. The login screen must appear. After login, the Logs explorer must show live butler entries.

### Implementation

- [ ] T015 [US4] In the Cloudflare Zero Trust dashboard, add a new public hostname ingress rule: subdomain `observe`, domain `<your-tunnel-domain>`, service type `HTTP`, destination `openobserve:5080`. Save and wait for propagation (~30 seconds).
- [ ] T016 [US4] Verify remote access: open `https://observe.<tunnel-domain>` from an external browser session (or a private/incognito window on a different network). Confirm: (a) login screen is shown before any log data; (b) after authenticating with `OPENOBSERVE_ROOT_EMAIL` / `OPENOBSERVE_ROOT_PASSWORD`, the Logs explorer loads and shows butler log entries; (c) `curl -s -o /dev/null -w "%{http_code}" https://observe.<tunnel-domain>/api/default/butler/_search` without auth headers returns `401`.

**Checkpoint**: US4 fully functional — remote monitoring available through the existing Cloudflare Tunnel without any new tunnel infrastructure.

---

## Final Phase: Polish & Cross-Cutting Concerns

- [ ] T017 [P] Update `README.md` to add a brief "Monitoring" subsection under Getting Started that links to `specs/002-openobserve-logging/quickstart.md` and notes the OpenObserve UI URL (`http://localhost:5080` locally, `https://observe.<tunnel-domain>` remotely)
- [ ] T018 Run full end-to-end smoke test per `specs/002-openobserve-logging/quickstart.md` from a clean `.env` (delete `openobserve_data` volume, re-add credentials, `make dev`) to confirm first-run bootstrap, login, log ingestion, field filtering, and `make dev-down` clean teardown all work correctly

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies — start immediately
- **Foundational (Phase 2)**: Depends on Phase 1 (butler label must exist before Vector config references it conceptually; named volumes declared before services reference them)
- **US1 (Phase 3)**: Depends on Phase 2 — OpenObserve service added after named volume exists
- **US2 (Phase 4)**: Depends on Phase 2 and US1 (Vector depends on OpenObserve being healthy) — but only in terms of start order, not task authoring order
- **US3 (Phase 5)**: Depends on US2 (structured fields cannot be verified until logs are flowing)
- **US4 (Phase 6)**: Depends on US1 (OpenObserve must be running and authenticated); independent of US2/US3
- **Polish (Final Phase)**: Depends on all user stories complete

### User Story Dependencies

- **US1 (P1)**: Can start after Phase 2 — no dependency on other stories
- **US2 (P2)**: Can start after Phase 2 — depends on US1 only for service startup ordering
- **US3 (P3)**: Depends on US2 being verified (logs must be flowing before field filtering can be tested)
- **US4 (P4)**: Can start after US1 — independent of US2 and US3

### Parallel Opportunities

Within Phase 1: T002 and T003 can run in parallel (different compose files).  
Within Phase 2: T004 and T005 can run in parallel (different compose files). T006 can run in parallel with T004/T005.  
Within Phase 3: T007 and T008 can run in parallel (different compose files).  
Within Phase 4: T010 and T011 can run in parallel (different compose files).  
Within Final Phase: T017 can run in parallel with T018.

---

## Parallel Example: Phase 3 (US1)

```text
# After Phase 2 is complete:
Task T007: Add openobserve service to docker-compose.yml
Task T008: Add openobserve service to docker-compose.dev.yml
# Both edit different files — run concurrently, then proceed to T009
```

---

## Implementation Strategy

### MVP First (US1 + US2 only)

1. Complete Phase 1 (Setup)
2. Complete Phase 2 (Foundational)
3. Complete Phase 3 (US1 — authentication gate)
4. Complete Phase 4 (US2 — log ingestion)
5. **STOP and VALIDATE**: Authenticated operator can see butler logs in OpenObserve
6. US3 and US4 add filtering and remote access on top of this working foundation

### Incremental Delivery

1. Setup + Foundational → credentials and Vector config ready
2. US1 → OpenObserve running, login enforced ← demonstrate to owner
3. US2 → Butler logs flowing into OpenObserve ← main monitoring value delivered
4. US3 → Field-level filtering verified ← investigative capability unlocked
5. US4 → Remote access via tunnel ← away-from-home monitoring enabled

---

## Notes

- `[P]` tasks touch different files — they can be given to an agent as parallel subtasks
- No Go source code is changed in any task — if a task appears to require editing `.go` files, it is out of scope for this feature
- Verification tasks (T009, T012, T014, T016) require the Docker stack to be running — they cannot be parallelised with service-addition tasks in the same phase
- `make dev-down` between phases is not required; the stack can stay up across phase transitions
- Vector's `docker_logs` source reads from the Docker daemon socket — the `butler` container does not need to be restarted after the label is added, but Vector must be started after the label is in place
