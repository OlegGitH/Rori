# Getting started

This guide takes you from a clone to a reviewed result, and then to a command
that runs on a computer only after you approve it.

## What you need

- Docker with Docker Compose v2, running.
- `curl` and `git`.
- For real work: an API key from a model provider. A chat subscription is not an
  API key.

Go and Node.js are needed only for development.

## Look around without a key

```sh
git clone https://github.com/OlegGitH/Rori.git
cd Rori
make demo
```

The demo uses a **simulated model** with canned answers. It makes no request to a
model provider and costs nothing. Use it to see how a run and its review work, not
to judge the quality of agent work.

The demo is separate from a real installation. It has its own containers, data and
credentials, and its console is on <http://127.0.0.1:3080>. It needs Docker Compose
2.24.4 or newer. Remove it with `make demo-stop`.

## Install

```sh
./setup.sh
```

The script:

1. checks that Docker and Compose work;
2. creates `.env` and `.paro/vault.key` if they do not exist;
3. builds the images and starts PostgreSQL, Redis, Temporal, the API, the worker
   and the console;
4. applies database migrations and checks every service;
5. prints a sign-in token and opens the login page.

Everything listens on `127.0.0.1` only. Running the script again keeps your
credentials and data. Use `./setup.sh --no-open` to skip the browser.

If a port is taken, set `RORI_CONSOLE_PORT`, `RORI_API_PORT` or
`RORI_TEMPORAL_PORT` in `.env`. By default the images are built from your checkout.
To download the images of a published release instead, check out its tag and set
`RORI_VERSION` to that tag, for example `RORI_VERSION=v0.3.0`.

## Add a model provider

1. Open <http://127.0.0.1:3000/login> and paste the token.
2. Go to **Settings → Credential vault** and add a key.
3. Run its **Test** with an exact model ID. The test sends one small request, which
   the provider may charge for.

The default routes use OpenAI for the executive, Gemini for research and Anthropic
for engineering and the critic. A specialist whose provider has no key falls back
to the executive's model, so one OpenAI key is enough to start. The review is more
independent when the critic uses a different provider. To start with another
provider, change the routes as described in [model providers](model-providers.md#routes).

New organizations have spending limits: $2 per run, $25 per day and $300 per
month. Change them under **Settings → Models & costs → Costs & budgets**.

## Run something

Open **Work → Runs** and choose **Launch mission**. Start with a bounded question:

> Compare PostgreSQL advisory locks and a Redis lease for a job scheduler with
> three workers. Give a recommendation and list what you could not verify.

You will see the executive create jobs, the specialists report, and the critic
score each report. Closing the browser does not stop the run.

To see the recovery, restart the worker while the run is active:

```sh
docker compose restart worker
```

The run continues from its last saved step. If the restart interrupted a model request, that
can take up to about five minutes, because Rori first makes sure the old request is no longer
active.

Specialists can read public web pages and GitHub repositories only on hosts you
allow. Add hosts under **Settings → Tools & network → Network access**, for example
`api.github.com`.

## Connect a computer

For read-only access, open **Agents → Computers → Provision a computer**, run the
downloaded installer on that computer, compare the fingerprint it prints with the
one in the console, and choose **Verify and activate**. The agent can then report
system facts and list and read files in one workspace.

## Approve a command

The console installer cannot grant command execution. To try it, enroll from the
command line on a machine you do not mind experimenting with. This needs Go to
build the agent.

```sh
make build
export RORI_API_TOKEN=...            # an administrator token, for enrollment only
bin/rori-device enroll \
  -server http://127.0.0.1:8080 \
  -workspace "$HOME/rori-test" \
  -capabilities system.info,workspace.list,workspace.read,command.run \
  -allow-command git
unset RORI_API_TOKEN
bin/rori-device run
```

The workspace directory must exist. Then, in the console:

1. Check that the computer is listed under **Agents → Computers**. It is active
   at once, because an administrator token enrolled it.
2. Submit a `command.run` job there, for example with the input
   `{"argv": ["git", "--version"], "cwd": ""}`.
3. Open **Work → Approvals**. Check the target, the arguments and the hash, then
   approve or deny.

An approval covers that one request. The result comes back as a signed receipt
under **Observe → History → Audit**. See [command.run](computer-agents.md#commandrun)
for the allowlist rules.

## From the terminal

```sh
make build
export RORI_API_TOKEN=...    # the token printed by setup.sh
./bin/rori -prompt "List the risks of storing sessions in Redis."
```

Run `./bin/rori` with no flags for an interactive session. See the
[CLI reference](api-and-clients.md#cli).

## Stop or remove

```sh
make down      # stop and keep data
make start     # start again
```

`docker compose down --volumes` deletes the database permanently.

## Next steps

- [Operator guide](operator-guide.md): users, remote access, backups and upgrades.
- [Security and authority](security-and-authority.md): read this before you connect
  a computer that matters.
