# CyberGuard operator website

Rori internal project, separate operator site on `127.0.0.1:3900`. Its Node BFF holds only expiring browser sessions; durable security records, credentials and tasks live in the Rori backend.

Read the operator guide at [`docs/cyberguard.md`](../../docs/cyberguard.md), also published at Rori `/docs/cyberguard` and summarized in the site's Guide tab.

```sh
CYBERGUARD_PROJECT_ID=YOUR_PROJECT_ID RORI_API_URL=http://127.0.0.1:8080 node web/cyberguard/server.mjs
node --test web/cyberguard/tests/*.test.mjs
go test ./internal/cyberguard ./cmd/cyberguard-agent
```

Browser tests import the root web workspace's Playwright installation. PostgreSQL/API tests require the repository's isolated `TEST_DATABASE_URL` setup. No test invokes a paid model.

Environment:

- `CYBERGUARD_PROJECT_ID`: required, pins project-specific lists and creates.
- `RORI_API_URL`: Rori origin; HTTPS for remote connections.
- `CYBERGUARD_PUBLIC_URL`: browser origin, used for CSRF checks and Secure cookies.
- `MISSION_CONTROL_PUBLIC_URL`: link back to the Rori console.
- `CYBERGUARD_ALLOW_INTERNAL_HTTP=true`: only for a private Docker service-network API hop. Public origins still require TLS.
- `HOST`, `PORT`: default `127.0.0.1:3900`.

Do not expose the upstream API token in a browser bundle. Collectors use their own hashed, asset-scoped credentials and cannot approve protection. Unknown or stale delivery is displayed explicitly. Human review, synthetic labelling, and independent verification are required; see the guide for current production certification boundaries.
