# Fly-Brain changes

## Unreleased

Local development: the website server accepts plain HTTP to `host.docker.internal`, the Docker host alias that `compose.local-dev.yaml` uses to reach the API on the same machine. Other non-HTTPS API origins are still refused.

## 0.1.2 — 2026-10-19

Private idea collections now load from the organization project workspace and save with version checks. Concurrent edits preserve the unsaved draft, exports, and explicit reload. Unconfirmed saves retain their exact operation key for safe retry, including authenticated user and project scoped browser-session recovery. Legacy local ideas and bundled examples require explicit copying to the server. Public pages show bundled demonstration ideas without reading private browser storage. Viewer controls enforce read-only access.

The Node website server proxies only the typed workspace endpoint with authentication, same-origin writes, bounded JSON and backend redirect rejection. This idea map does not run scientific experiments.

Previous source batch: 0.1.1 (private website access); this batch: 0.1.2. Local deployment evidence is recorded by the coordinating release task.
