# Agent Plugin Studio 0.1.1

A separate private React/TypeScript idea-to-task application controlled by Rori. Uses a lightweight Node BFF and the parent workspace’s pinned Rolldown toolchain, without another Next development server.

From the repository root:

```sh
npm run build --prefix web/plugin-studio
python3 scripts/provision-plugin-studio.py
npm start --prefix web/plugin-studio
```

Open `http://127.0.0.1:3800`. The Go API and PostgreSQL must be available. Model runs additionally require the Temporal worker, Redis and a working configured model route. Task-only does not invoke a model.

The server reads only `PLUGIN_PROJECT_ID`, `JARVIS_API_URL`, `JARVIS_CONTROL_URL`, `PLUGIN_PUBLIC_URL`, `PORT` and `HOST` from its own `.env.local`. Owner/provider credentials are not inherited or copied by provisioning. API and public origins are validated; remote origins require HTTPS. Set `PLUGIN_PUBLIC_URL` when changing port or hosting origin. The listener defaults to loopback.

`npm test`, `npm run typecheck`, `npm run test:e2e`. The browser suite builds first and uses synthetic fixtures on 3811; it does not touch production records or providers. Shared dependencies are installed under `web/node_modules` using the parent lockfile. No additional dependency installation is required for this monorepo.

Full user documentation: `docs/agent-plugin-studio.md`, rendered in Rori at `/docs/agent-plugin-studio` and linked from the website’s How it works tab.

## Boundaries

Starter ideas and anticipated value are unvalidated hypotheses. Native completion means planning output; Alien reports require human review. No plugin marketplace, actual plugin installation, signing service or automatic deployment is connected. Requested permissions and workspace paths do not grant authority. Sessions are bounded and process-local; PostgreSQL holds persistent work and ideas. Restarting the web server signs browsers out while preserving records.

## Health Sentinel contribution

The private [Health Sentinel 0.1.0 library](plugins/health-sentinel/README.md) provides scoped read-only observations through injected transports. Run `npm run test:health-sentinel` for its deterministic tests. It is not wired into the studio runtime or deployed; adapter review, endpoint authorization, host compatibility validation and separate release approval remain required. See [CHANGELOG.md](CHANGELOG.md) for the studio 0.1.0 → 0.1.1 batch.
