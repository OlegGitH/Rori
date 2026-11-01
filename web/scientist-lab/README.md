# Citizen Scientist Lab 0.1.1

A separate private research application controlled by Rori. Structured research records, linked hypotheses/evidence, immutable predictions, locked confirmatory methods, saved synthetic trials, replay integrity, publications and a personal research roadmap.

1. Migrate and start the existing Go Rori backend and PostgreSQL.
2. Run `python3 scripts/provision-scientist-lab.py` from the repository root.
3. Run `npm run dev` here; open http://127.0.0.1:3600.
4. Sign in with the same Rori identity. The current local password is `1234`.

The schema is embedded in `internal/science/schema.json`; database migration31 is in `internal/state/migrations`. The typed client service can be replaced without coupling UI components to starter data. The built-in runner executes bounded **synthetic reference fixtures**, not real autonomous-agent experiments.

Full user/operator guide: `docs/citizen-scientist-lab.md`, rendered in Rori at `/docs/citizen-scientist-lab`.

`npm test`, `npm run typecheck`, `npm run build`, `npm run test:e2e` (running local backend required). The browser suite creates labelled records and synthetic runs. Docker Compose requires an existing protected API; see the guide before deployment.

## Changelog

### 0.1.1 — 19 October 2026

- Methodology review state and fixture selections reset when the saved record version changes. A review for an older protocol no longer appears as the review of its revision.
- Locking a confirmatory method restores its preregistered failure setting, and retries within one version retain their operation key.
- Added a credential-free browser fixture suite (`npm run test:fixture`) covering revision, lock and review retry behavior. The fixture uses a mock API and makes no model calls. Production rollout requires rebuilding/restarting the standalone app; source checks alone do not verify deployment.
- `SCIENCE_BUILD=1 npm run build` followed by `SCIENCE_BUILD=1 npm start` uses the separate `.next-build` standalone output and its matching static assets.

## 0.2.0 — 1 November 2026

A measured local child-process crash/restart runner now complements the explicitly synthetic fixtures. Measurements capture actual process IDs, elapsed time, file effects and immutable trial integrity. This does not validate production agents or scientific generalization.
