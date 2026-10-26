# Operations

## Prerequisites

For the standard installation:

- Docker Desktop or Docker Engine;
- Docker Compose;
- `curl`;
- enough disk space for PostgreSQL, Temporal history, images, and artifacts.

Go 1.25 and Node.js 22 are required only for development outside containers.

## Initial setup

```sh
./setup.sh
```

The script:

1. validates Docker and Compose;
2. creates `.env` and `.paro/vault.key` when absent;
3. builds images;
4. initializes PostgreSQL and Temporal;
5. applies migrations;
6. starts API, worker, Mission Control, and World Future Radar;
7. runs health checks;
8. copies the bootstrap token when supported;
9. opens the login page in an interactive terminal.

It preserves existing secrets and volumes when run again.

For private multi-computer access:

```sh
./setup.sh --remote
```

This requires Tailscale on the host and publishes only the console through
Tailscale Serve.

## Configuration

| Variable | Process | Purpose |
| --- | --- | --- |
| `POSTGRES_PASSWORD` | PostgreSQL initialization | Administrative database password |
| `JARVIS_DB_PASSWORD` | API/worker | Restricted application-role password |
| `JARVIS_API_TOKEN` | API and clients | Initial bootstrap bearer token |
| `JARVIS_DISABLE_BOOTSTRAP_TOKEN` | API | Disable environment-token authentication |
| `JARVIS_ALLOW_SHORT_BOOTSTRAP_TOKEN` | API/console | Development-only short token mode |
| `OPENAI_API_KEY` | Worker | Optional worker-only credential override |
| `OPENAI_MODEL` | API | Default model frozen into new runs |
| `OPENAI_BASE_URL` | Worker | HTTPS-compatible provider endpoint or local test endpoint |
| `GEMINI_API_KEY` / `GEMINI_BASE_URL` | Worker | Optional Gemini environment override |
| `ANTHROPIC_API_KEY` / `ANTHROPIC_BASE_URL` | Worker | Optional Anthropic environment override |
| `PERPLEXITY_API_KEY` / `PERPLEXITY_BASE_URL` | Worker | Optional Perplexity Agent API override |
| `MISTRAL_API_KEY` / `MISTRAL_BASE_URL` | Worker | Optional Mistral environment override |
| `GROQ_API_KEY` / `GROQ_BASE_URL` | Worker | Optional Groq environment override |
| `OPENROUTER_API_KEY` / `OPENROUTER_BASE_URL` | Worker | Optional OpenRouter environment override |
| `JARVIS_API_URL` | Console/CLI | Private Go API location |
| `RADAR_APP_INTERNAL_URL` | Mission Control | Private Radar health location |
| `RADAR_APP_PUBLIC_URL` | Mission Control | Browser-visible Radar base URL |
| `TEMPORAL_BIND_ADDRESS` | Compose | Host binding for Temporal frontend |
| `TEMPORAL_ADDRESS` | API/worker | Temporal frontend address |
| `TEMPORAL_NAMESPACE` | API/worker | Temporal namespace, default `jarvis` |
| `REDIS_URL` | API/worker | Distributed rate limits, provider leases, and circuit state |
| `WORKOS_ISSUER` / `WORKOS_AUDIENCE` | API | Strict access-token validation |
| `WORKOS_API_KEY` / `WORKOS_WEBHOOK_SECRET` | API | Admin Portal links and signed identity events |
| `WORKOS_CLIENT_ID` / `WORKOS_COOKIE_PASSWORD` | Console | AuthKit hosted session |
| `JARVIS_KMS_KEY` | API/worker | Cloud KMS key resource for provider credentials |

Do not commit `.env`, `.paro/vault.key`, device identities, backups, or generated
tokens.

## Routine commands

```sh
make start        # start existing containers
make status       # run service and endpoint checks
make logs         # follow API and worker logs
make down         # stop services and keep data
make up           # rebuild and start
make backup       # dump the application database
```

`make status` verifies configuration, vault key, Docker, PostgreSQL, Temporal,
API, worker, Mission Control, Radar, and HTTP health endpoints.

### Develop locally without losing the existing workspace

For a source-built console and backend, keep PostgreSQL, Redis, and Temporal
in the existing Docker volumes. Do not start a new temporary database when
Docker is unavailable: it will show an empty workspace instead of the saved
projects, keys, devices, and execution history.

`compose.local-dev.yaml` publishes PostgreSQL on `127.0.0.1:55433` and Redis
on `127.0.0.1:56379`. These loopback ports are for local development only.
Set `DATABASE_URL` in the private `.env` to the `jarvis` database role on that
PostgreSQL endpoint, `REDIS_URL=redis://127.0.0.1:56379/0`, and
`TEMPORAL_ADDRESS=127.0.0.1:7233`. Keep
`JARVIS_VAULT_KEY_FILE` pointing at the original `.paro/vault.key`; replacing
the key will prevent decrypting saved credentials.

```sh
make local-backend       # build, migrate, and run the API and worker
make web-dev             # run the source console in a separate terminal
make local-backend-stop  # stop the host API and worker; retain saved data
```

The launcher refuses to create a missing `paro_postgres-data` volume or use
a temporary database. It stops the container API, worker, and console to
avoid conflicting services, while retaining the original database and Temporal
history. Native service PIDs and logs are under `.paro/`; restarting the
launcher reconnects to the same records. Radar and Fly-Brain remain separate
container applications on ports 3100 and 3200.

Use `make up` for the complete container deployment. Stop the native API,
worker, and console first. Do not run both backends against different databases
on the same dashboard URL.

## Startup and shutdown behavior

Services use `restart: unless-stopped`. PostgreSQL and Temporal preserve their
data in the `postgres-data` volume. API and worker processes are disposable and
reconstruct their work from PostgreSQL and Temporal.

`jarvisd` has explicit `api`, `worker`, `migrate`, `reencrypt-credentials`, and
`health` modes. API and worker modes only start after the database schema and
their required dependencies are ready. The API exposes `/readyz`: it returns
`503` while starting or stopping and `200` only while the service can accept
work. `/healthz` continues to verify the database-backed API path. The `health`
mode probes `/readyz` by default; override it with `JARVIS_HEALTH_URL`.

On `SIGINT` or `SIGTERM`, the API cancels the outbox dispatcher and allows up to
10 seconds for HTTP shutdown. The worker stops accepting Temporal work and has
a 15-second lifecycle timeout. A timeout exits with an error so the service
manager can record and restart an incomplete shutdown.

Recommended shutdown:

```sh
docker compose stop console radar api worker temporal postgres
```

Normal `make down` removes containers and networks but preserves named volumes.
Do not use `docker compose down --volumes` unless permanent data deletion is
intended.

## Health and diagnosis

```sh
make status
docker compose ps
docker compose logs --tail=200 api worker
docker compose logs --tail=200 postgres temporal
curl -fsS http://127.0.0.1:8080/healthz
curl -fsS http://127.0.0.1:8080/readyz
curl -fsS http://127.0.0.1:3000/login >/dev/null
curl -fsS http://127.0.0.1:3100/api/health
```

Common failure boundaries:

| Symptom | Check |
| --- | --- |
| API unhealthy | PostgreSQL health, migrations, database password, vault key |
| Worker unhealthy | Temporal namespace, database, vault key, provider configuration |
| Runs remain queued | API dispatcher logs and Temporal availability |
| Model generation fails | Active provider credential, endpoint, model, provider error event |
| Device offline | Resident service logs, public HTTPS URL, device status, system time |
| Browser says backend unavailable | Console `JARVIS_API_URL`, API health, cookie/token validity |
| Radar card says unreachable | `radar` container health and `RADAR_APP_INTERNAL_URL` |

## Backup

```sh
make backup
```

This writes a mode-0600 compressed application database dump under `.backup/`.
It does not include:

- Temporal databases;
- `.paro/vault.key`;
- device private identities;
- external object storage, once introduced.

For complete machine recovery, back up the PostgreSQL volume so application and
Temporal histories remain consistent. Store `.paro/vault.key` separately in a
secure secret manager. A database backup cannot decrypt provider credentials
without it.

## Restore

```sh
make restore FILE=.backup/paro-YYYYMMDDTHHMMSSZ.sql.gz
```

Restore stops API and worker, restores the application database, and restarts
them. Validate the restore with `make status` and a read-only inspection before
submitting new work.

A complete disaster restore also requires the compatible Temporal databases and
the original vault key.

## Upgrade

1. Record the current application version and image digests.
2. Run `make backup` and back up the complete PostgreSQL volume.
3. Stop API and worker.
4. Build the new images.
5. Run the one-shot migration service.
6. Start API and worker.
7. Rebuild/start the console.
8. Run `make status`, smoke tests, and a recovery test.
9. Publish a full HTML test report.

```sh
docker compose stop api worker
docker compose build
docker compose up migrate
docker compose up -d api worker console
make status
```

Temporal workflow code must remain replay-compatible. Register a new workflow
name for an incompatible orchestration change.

## Remote access

```sh
make remote-on
make remote-status
make remote-off
```

Keep API, Temporal, and PostgreSQL bound to loopback or private container
networks. Use Tailscale grants to limit which users and devices can reach the
console HTTPS endpoint.

## Production deployment

The Compose topology remains a one-host development and recovery environment.
The GCP beta topology is defined in `deploy/terraform`, including Cloud Run,
Cloud SQL HA/PITR/DR, Memorystore, KMS, Secret Manager, Cloud Armor, and the
worker pool. Follow the GCP runbook and the
[Private SaaS beta hardening](private-saas-beta-hardening.md) gates before
releasing external invitations.

## Verify real execution, not just a running dashboard

A green API health check proves that its process responds. It does not prove that a provider has credits, a computer is online, or a mission completed.

1. Check **Dashboard → Setup & health**. Provider checks reflect saved credential tests; use the vault's test action when they are stale. A computer needs an active identity **and a heartbeat within 90 seconds** to count as online. An active registration without a recent heartbeat is reported separately.
2. Run `sh scripts/smoke.sh` after all local servers are ready. This checks API authentication, browser cookies, the live dashboard snapshot, Radar and Fly-Brain. It performs no autonomous model mission.
3. Submit a small, read-only task from **Missions**. Check its saved run ID, Temporal workflow ID and ordered events. A completed answer proves the tested model route worked. A `waiting_provider` run proves that work paused, not that the requested answer exists.
4. If the provider reports exhausted credits, fund the account that issued the configured key, then use **Resume run**. Do not change budgets or API keys merely to hide the waiting state. Preserve the run and its saved checkpoints.
5. In **Project scans**, select the projects each watcher should inspect and request a scan. Check its actual completion time and recorded findings. These are read-only checks of persisted project/task/cost/security records; they are not a penetration test, source-code scan or successful financial analysis.

Local short-password sign-in requires `JARVIS_ALLOW_SHORT_BOOTSTRAP_TOKEN=true` in both the Go API's and each relevant Next.js process's environment. Keep this confined to local development; production rejects bootstrap authentication. Rebuilding an API does not automatically update an already-running Temporal worker: restart both from the verified binary when provider activity code changes.

GPT-4.1 is a [non-reasoning model](https://developers.openai.com/api/docs/models/gpt-4.1). Its OpenAI adapter omits reasoning-specific wire parameters even when the run's frozen orchestration configuration contains an effort setting. Reasoning-capable routes retain effort and encrypted continuity.

Use a separate Temporal namespace for integration-test databases. A test API connected to the production namespace can leave periodic workflows for organizations that do not exist in the production database. Verify namespace, database and organization ownership before cleaning up those workflows.
