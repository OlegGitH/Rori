# Operator guide

How to install, configure, back up, upgrade and diagnose a Rori installation. The
supported setup is one host with Docker Compose.

## Install

```sh
./setup.sh             # this computer only
./setup.sh --no-open   # do not open a browser
./setup.sh --remote    # also publish the console to your Tailscale network
```

It needs Docker with Compose v2 and `curl`. It creates `.env` and
`.paro/vault.key` if they are missing, builds the images, applies migrations,
starts the services and checks them. Running it again keeps credentials and data.

| Service | Host address |
| --- | --- |
| Console | `127.0.0.1:3000` |
| API | `127.0.0.1:8080` |
| Temporal | `127.0.0.1:7233` |
| PostgreSQL, Redis | none |

`temporal-schema`, `temporal-namespace` and `migrate` run once and exit.

## Daily commands

```sh
make start      # start an existing installation and check it
make status     # check services and endpoints
make logs       # follow API and worker logs
make up         # rebuild and start
make down       # stop, keep data
make backup     # dump the application database
```

Do not use `docker compose down --volumes` unless you want to delete all data.

## Configuration

Settings live in `.env`. [`.env.example`](https://github.com/OlegGitH/Rori/blob/main/.env.example)
lists them with comments. The most useful ones:

| Setting | Purpose |
| --- | --- |
| `RORI_API_TOKEN` | First administrator's sign-in token |
| `RORI_DISABLE_BOOTSTRAP_TOKEN` | Set `true` once you have a personal administrator token |
| `OPENAI_API_KEY`, `ANTHROPIC_API_KEY`, ... | Provider keys from the environment. They take precedence over vault keys |
| `RORI_QUICK_MODEL`, `RORI_STANDARD_MODEL`, `RORI_HARD_MODEL` | Executive routes by difficulty |
| `RORI_RESEARCH_MODEL`, `RORI_ENGINEERING_MODEL`, `RORI_CRITIC_MODEL` | Specialist routes |
| `RORI_*_BUDGET_*` | Starting limits for a new organization |
| `RORI_WEB_READ` | `allowlist` (default), `open` or `off` |
| `RORI_GITHUB_TOKEN` | Optional read-only token for `github_read` |
| `RORI_MCP_CALLS` | `on` (default) or `off` |
| `RORI_SMTP_*` | Outgoing mail for [notifications](notifications.md) |
| `RORI_PLATFORM_ADMIN_EMAILS` | Who may manage [organizations](tenancy.md) |
| `MISSION_CONTROL_PUBLIC_URL` | Console address used in links |
| `TEMPORAL_BIND_ADDRESS` | Host address for Temporal, default `127.0.0.1` |

After a change, run `docker compose up -d` so the containers pick it up.

Never commit `.env`, `.paro/`, `.backup/` or a device identity.

### The vault key

`.paro/vault.key` encrypts provider keys. Store a copy in a password manager or
secret store, apart from database backups. If you lose it, saved provider keys
cannot be recovered. If you replace it, they cannot be decrypted.

## Users and tokens

Sign in the first time with `RORI_API_TOKEN`. Then:

1. Open **Settings → Users** and create an account for each person.
2. Issue a personal token. It is shown once and expires after 30 days unless you
   choose another date.
3. Test a personal administrator token, set `RORI_DISABLE_BOOTSTRAP_TOKEN=true`
   and restart the API.

| Role | Can |
| --- | --- |
| Admin | Everything in the organization, including users, keys and computers |
| Operator | Start and cancel work, approve or deny actions, manage projects |
| Viewer | Read |

A local browser session lasts 12 hours. `RORI_ALLOW_SHORT_BOOTSTRAP_TOKEN` permits
a very short token for local development. Never enable it on a shared host.

## Remote access

Keep the API, databases and Temporal on loopback or a private network. Publish
only the console, over HTTPS. It also forwards the device protocol, so computers
need no other address.

With Tailscale installed and signed in on the host:

```sh
make remote-on       # publish the console inside your tailnet and print its URL
make remote-status
make remote-off
```

Tailscale Serve keeps this setting after a restart. Limit who can reach port 443
on the host with a Tailscale grant. A reverse proxy such as Caddy also works.

## Back up

```sh
make backup
```

This writes a compressed dump of the application database under `.backup/`,
readable only by you. It does **not** contain:

- Temporal's databases, which hold the history of unfinished runs;
- `.paro/vault.key`;
- device private keys.

For full recovery of a machine, also back up the `paro_postgres-data` Docker
volume while the services are stopped, and keep the vault key separately. The dump
itself is not encrypted.

## Restore

```sh
make restore FILE=.backup/paro-YYYYMMDDTHHMMSSZ.sql.gz
```

The script checks the file, stops the API and worker, restores in one transaction
and starts them again. It **replaces** the current application data. Afterwards run
`make status` and read some records before you submit new work.

## Upgrade

1. Read the changelog and run `make backup`. Back up the volume too.
2. Fetch the new version.
3. Rebuild, migrate and start:

   ```sh
   docker compose stop api worker
   docker compose build
   docker compose up migrate
   docker compose up -d
   make status
   ```

There are no supported downgrades. To go back, restore the backup with the old
version.

## Diagnose problems

```sh
make status
docker compose ps
docker compose logs --tail=200 api worker
curl -fsS http://127.0.0.1:8080/healthz    # API and database
curl -fsS http://127.0.0.1:8080/readyz     # 200 only while it can accept work
```

| Symptom | Check |
| --- | --- |
| API unhealthy | PostgreSQL, migrations, database password, vault key |
| Runs stay `queued` | Worker and Temporal logs, API log |
| Run seems stuck after a worker crash | Wait five minutes. An interrupted model request must expire before it is sent again |
| Run is `waiting_provider` | Provider credit, rate limit or a spending limit. Fix it, then choose **Resume run** |
| Model call fails | Test the key in the vault, check the exact model ID |
| Web or GitHub reads refused | Add the host under **Settings → Tools & network → Network access** |
| Computer offline | Agent log, URL, system clock, status in the console |
| Command refused on the computer | [Allowlist on that computer](computer-agents.md#commandrun) |

A healthy API does not prove that a provider has credit, that a computer is online
or that work succeeds. The **Home** page combines these checks from saved records.

## Processes

`rorid` has five modes: `api`, `worker`, `migrate`, `reencrypt-credentials` and
`health`. On `SIGTERM` the API allows 10 seconds for open requests and the worker
15 seconds. Both can be killed at any time: they rebuild their work from PostgreSQL
and Temporal. You may run several workers.

## Production mode

`RORI_ENV=production` makes startup fail unless the bootstrap token is off and
WorkOS sign-in, Cloud KMS and TLS Redis are configured. It exists for the managed
deployment in `deploy/terraform`, which nobody has proven in production. The
Compose installation runs in development mode, with locally encrypted provider
keys and personal tokens.

## Names that still say jarvis

Rori was called JARVIS. Some identifiers keep that name, because stored data and
installed agents depend on them:

- the PostgreSQL role `jarvis` and the `jarvis_*` SQL functions;
- the Temporal namespace, task queue and workflow names, such as `JarvisRunV3`;
- the role name `jarvis` for the executive agent in the API;
- the `X-Jarvis-*` device signature headers;
- the installed computer agent: `~/.local/bin/jarvis-device`, `~/.jarvis` and its
  service name;
- the console's session cookie, `jarvis_access`.

The database and Docker project are named `paro`, for the same reason.

A setting still named `JARVIS_*` works in the services and CLIs when the `RORI_*`
one is absent, and is reported in the log. The console reads only `RORI_*`. To
rename the keys in `.env`, run `scripts/rename-env.sh`, which keeps a backup.
