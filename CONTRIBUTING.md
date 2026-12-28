# Contributing to Rori

Thank you for helping. Bug reports, documentation fixes, tests and code are all
welcome. This guide explains how to set up a development environment, which
checks a change must pass, and the rules that keep Rori's safety guarantees
intact.

## Before you start

- **Small fixes** (typos, documentation, focused bug fixes): open a pull request.
- **Larger changes** (new features, schema changes, changes to authority,
  approvals, durable execution or the device protocol): open an issue first
  so we can agree on the approach before you spend time on it.
- **Security issues**: do not open a public issue. Follow [SECURITY.md](SECURITY.md).

By taking part you agree to follow the [code of conduct](CODE_OF_CONDUCT.md).
[Governance](GOVERNANCE.md) explains how decisions are made and how to become a
maintainer.

## Your first contribution in 15 minutes

You need Git, Go and Node.js. No Docker and no API key.

```sh
git clone https://github.com/<you>/Rori.git && cd Rori
git switch -c my-change
make test                                  # Go tests
cd web && npm ci && npm run test:unit      # console tests
```

1. Pick a [good first issue](https://github.com/OlegGitH/Rori/contribute) and comment
   that you are taking it, or fix something that confused you in the documentation.
2. Make one focused change with a test.
3. Push your branch and open a pull request. An unfinished draft is welcome: say what
   you are unsure about.

You may use AI tools. You are responsible for what you submit: read it, run it, and be
able to explain it. Pull requests that nobody has tested will be closed.

### Where things are

| You want to change | Start in |
| --- | --- |
| A page in the console | `web/src/features/` |
| What an agent is told, or its tools | `internal/agents/` |
| A model provider | `internal/provider/`, then `cmd/rorid/provider_factory.go` |
| How a run proceeds | `internal/durable/` |
| Approvals, storage, tenant isolation | `internal/state/` |
| The program on your computer | `cmd/rori-device/`, `internal/device/` |
| Documentation | `docs/` |

## Development environment

| Tool | Version |
| --- | --- |
| Docker with Compose v2 | Required for PostgreSQL, Redis and Temporal |
| Go | 1.26 or newer (CI uses 1.26.12) |
| Node.js | 24 (CI uses 24.22.1) |
| Python 3 | For test reports and some scripts |

Start the full stack once to generate `.env` and the local services:

```sh
./setup.sh --no-open
```

For day-to-day work on the console, run the Next.js dev server against the
running backend:

```sh
make web-install
make web-dev           # http://127.0.0.1:3000
```

To run the API and worker natively against the same database, add these to
`.env`, then use `make local-backend` and `make local-backend-stop`:

```sh
DATABASE_URL=postgres://jarvis:<RORI_DB_PASSWORD>@127.0.0.1:55433/paro?sslmode=disable
REDIS_URL=redis://127.0.0.1:56379/0
TEMPORAL_ADDRESS=127.0.0.1:7233
RORI_VAULT_KEY_FILE=.paro/vault.key
```

The [operator guide](docs/operator-guide.md) covers the remaining commands.

> The console uses Next.js 16, which has breaking changes from earlier
> versions. Read [`web/AGENTS.md`](web/AGENTS.md) and the bundled Next.js
> documentation before changing routing or data fetching.

## Checks

Run these before you open a pull request. CI runs the same checks plus
security scanning.

```sh
make test          # Go unit tests with the race detector
make vet           # go vet
make web-check     # docs check, console unit tests, typecheck, lint and build
```

Depending on what you changed, also run:

| Change | Command |
| --- | --- |
| PostgreSQL repositories or migrations | `make integration` (uses a disposable database) |
| Console flows that cross the API | `make e2e` |
| Anything in `docs/` | `cd web && npm run docs:sync` |
| A dependency | `make licenses` (after `npm ci` in `web/`) |

`make test-all` writes a combined report of every layer. See
[testing](docs/testing.md) for the full test strategy.

## Rules that protect the safety model

Rori's value is in the guarantees it makes. A change that weakens one of these
will not be merged, however useful it is otherwise.

1. **No authority without a grant.** An agent must never gain a capability it
   was not given. `command.run` and outside-system effects always go through an
   exact approval bound to the proposal hash. Do not add a path that bypasses
   it, including for tests or internal callers.
2. **Effects happen at most once.** External actions are journalled before
   they are sent. An outcome that cannot be confirmed is recorded as `unknown`
   and is not retried.
3. **Workflows stay deterministic.** Temporal workflow code orchestrates only.
   HTTP calls, database access, time, randomness and model calls belong in
   activities or the API.
4. **Migrations are append-only.** Add a new Goose migration under
   `internal/state/migrations/` with the next number, starting at `00052`. Never fill a gap: existing
   installations already recorded the missing numbers and would skip the file. Never edit a migration that has shipped.
5. **Keep stable identifiers.** The database role and functions, Temporal
   workflow and queue names, device signature headers and the installed device
   service keep their established names, some of which still say `jarvis`.
   Renaming them breaks existing installations.
6. **Do not present demonstration data as live.** Every console route is
   classified in [`web/src/config/module-status.ts`](web/src/config/module-status.ts)
   as operational, derived, demonstration or planned. Register new routes there
   and keep the label honest.
7. **Never commit secrets.** `.env` files are ignored; keep it that way. Use
   obviously fake values in tests and add intentional fixtures to
   [`.gitleaks.toml`](.gitleaks.toml). Gitleaks runs in CI.

## Good first issues

Small, useful changes that do not touch the safety model. Open an issue to say
you are taking one.

- **Try a local model and report it.** Run a mission with Ollama, vLLM or LM Studio, and
  add the model and what worked to [model providers](docs/model-providers.md#local-models).
- **Let the console installer grant `command.run`.** Today it needs
  `rori-device enroll`. The harder part is asking for the allowlist on the
  computer and never sending it from the server. Discuss the design first.
- **Show the computer's allowlist in `rori-device`.** A `rori-device doctor`
  command could print the workspace, the capabilities and which allowed names
  are found on `PATH`.
- **Document a reverse proxy.** A tested Caddy example for remote access.
- **Test the computer agent on more systems.** Report which Linux distributions
  and Windows versions work, and fix the installer where it does not.
- **Shell completion and `-json` output for the `rori` CLI.**
- **Render Mermaid diagrams in the console's documentation.** They appear as
  code today; GitHub renders them.

## Documentation

Documentation lives in `docs/` and is also built into the console. After you
edit a document, regenerate the console copy:

```sh
cd web && npm run docs:sync
```

Do not edit `web/src/content/documentation.generated.json` by hand.
`npm run docs:check` (part of `make web-check`) fails when it is out of date.

Write for the reader who has to operate or change the system: say what is
implemented, what is not, and what a limitation means in practice.

## Commits and pull requests

- Use [Conventional Commits](https://www.conventionalcommits.org/):
  `feat: ...`, `fix(console): ...`, `docs: ...`, `test: ...`, `refactor: ...`.
- Keep each pull request focused on one change. Separate refactoring from
  behaviour changes.
- Add or update tests for every behaviour change.
- Include screenshots for visible console changes, on desktop and at 390 px wide.
- Fill in the pull request template, including how you tested.

## License

Rori is licensed under the [Apache License 2.0](LICENSE). Unless you state
otherwise, any contribution you submit for inclusion is licensed under the same
terms, as described in section 5 of the license. There is no separate
contributor agreement to sign.
