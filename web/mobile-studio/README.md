# Mobile App Studio

A separate private Rori project application for mobile ideas, existing apps, scoped agent assessments and approved prototype tasks.

See [the user/operator guide](../../docs/mobile-app-studio.md) for the complete workflow and honest connection status.

```sh
npm run dev --prefix web/mobile-studio
npm test --prefix web/mobile-studio
npm run typecheck --prefix web/mobile-studio
cd web/mobile-studio && ../node_modules/.bin/playwright test
```

Local port: 3700. Configure `STUDIO_PROJECT_ID`, `JARVIS_API_URL` and `JARVIS_CONTROL_URL` in `.env.local`. Uses the parent web dependency installation. Never add a provider key here.

Actual PostgreSQL isolation/idempotency/recovery tests live in `internal/state/mobile_studio_integration_test.go`. Browser fixtures are explicitly simulated; they do not establish actual native builds, market research or store releases.
