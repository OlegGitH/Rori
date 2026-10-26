# Investment Idea Lab

Separate private investment research application. JARVIS project **PRJ-006** tracks implementation and Alien Agent review.

```sh
export JARVIS_API_URL=http://127.0.0.1:8080
export INVESTMENT_PROJECT_ID=<project-id-from-artifacts/investment-lab/manifest.json>
npm run dev
```

Open http://127.0.0.1:3400 and sign in with your JARVIS personal token. Read the rendered guide at `/guide` or [the source documentation](../../docs/investment-idea-lab.md).

Runtime dependencies are pinned in the parent `web/package-lock.json`; install there with `npm ci`. This application deliberately owns its Next proxy and PostCSS configuration rather than inheriting Mission Control behavior.

Cards persist as organization-scoped PostgreSQL work inputs through typed Go API operations. Example cards are hypotheses, not market signals. The homepage contains US/European market research, the Twelve Data daily adapter, official Fed/ECB economic updates, 40 strategy definitions and native JARVIS research submission. Keys and exchange entitlements are required for prices. The technical index is descriptive, never a probability. Original cards and reports remain at `/research`. There is no order execution or backtest engine.

Official Alpaca MCP preparation is at `../../scripts/investment-mcp.sh`. Credentials are needed for a real connection. A stdio MCP client connection is separate from a future governed web/worker adapter.

Run `npm test`, `npm run typecheck`, `npm run build` and `npm run test:e2e`. Browser tests should use a separate database/API/app instance; configure `INVESTMENT_E2E_URL` and `JARVIS_E2E_TOKEN` accordingly.

## 0.2.5 — 19 October 2026

A failed or missing research response retains its original delivery key until a
valid run is acknowledged. Retrying unchanged instrument, saved configuration,
market snapshot and strategy setup reconnects to that submission. A changed saved
revision starts a distinct request; an acknowledged submission permits another
explicit run. Automatic news refresh does not rotate a pending research key.

Only opaque delivery keys and record IDs are kept in the tab's session storage,
allowing recovery after a same-tab reload. Credentials and research contents are
never stored there. If storage is blocked, recovery remains available while the
current service instance stays open. Closing the tab or clearing browser storage
ends that browser recovery; inspect Rori before resubmitting uncertain work.

These checks use mocked HTTP responses and do not launch actual research or
broker/provider requests. Source verification and release deployment have separate
evidence in the portfolio execution report.


## 0.2.6 — 21 October 2026

- Persist the project connection in the app’s server-side `.env.local` before restart. From the repository root run `python3 scripts/configure-project-app.py --app investment` to preview, then add `--apply` to save. Restart the frontend afterward. Only the saved project ID and backend/control origins are written; owner and provider credentials are not copied. Existing unrelated local settings are preserved.
- Sign-in now verifies access to the configured project, bounds request bytes before parsing, and fails without creating a cookie when configuration or project access is unavailable.
- `python3 -m unittest scripts/tests/test_configure_project_app.py` verifies configuration safety; `npm test --prefix web/investment-lab` covers the login contract.
