# Telegram Inbox · 0.1.2

Standalone local Inbox app, separate from the Rori dashboard. This first implementation displays persisted Telegram source connections, up to 100 latest saved items, and up to 100 events/versions per item. It includes admin source-policy setup, enable/disable controls, and operator/admin developer fixture import. There are no seeded production records.

## Start

Node 20 or newer. No installation or build step is required.

```sh
INBOX_PROJECT_ID=da4ec734a43134907365d0b59dd0c65a node web/inbox/server.mjs
```

Open `http://127.0.0.1:3300` and sign in with an owner-provided Rori personal access token. The backend must already implement this project's Inbox endpoints. The website does not configure bot credentials or contact Telegram.

Environment:

- `INBOX_PROJECT_ID`: required project ID, fixed at server startup.
- `JARVIS_API_URL`: backend origin, default `http://127.0.0.1:8080`. Origin only; credentials, paths, queries and fragments are rejected. Remote origins require HTTPS.
- `INBOX_PUBLIC_URL`: exact browser origin, default `http://127.0.0.1:3300`. Set this when changing port or publishing behind an existing HTTPS proxy; writes require this exact Origin. Remote origins require HTTPS and receive Secure cookies.
- `HOST`: listen address, default `127.0.0.1`.
- `PORT`: listen port, default `3300`.

The app does not read any bootstrap token from its environment. Login verifies the submitted token through `GET /v1/auth/me`; subsequent protected requests revalidate it. Tokens stay in server memory, indexed by a random HTTP-only `rori_inbox_session` cookie (`SameSite=Lax`, 24-hour expiry). Restarting the app signs everyone out. Sessions and login rate limits are bounded in memory; a multi-instance deployment needs a shared session store. Four-character temporary tokens are permitted only when both public and backend origins are loopback. Remote configurations require at least sixteen characters.

## API boundary

The browser uses `/api/session`, `/api/inbox`, `/api/inbox/items/{id}`, and the connection create/status/import routes. The BFF fixes the upstream project ID and permits only this allowlist. It does not follow upstream redirects. Writes require same-origin requests and JSON; request bodies are bounded to 1 MiB (login to 4 KiB), responses to 4 MiB, upstream calls to 7 seconds. CSP permits scripts, styles and connections from this app only. All dynamic source text uses DOM `textContent`; source links must use HTTPS on `t.me` or `telegram.me`.

Raw developer fixture JSON is syntax-checked and forwarded byte-for-byte without JavaScript number conversion. This preserves Telegram integer identifiers for the backend's precise parser. Stored identifiers are displayed as strings.

Creation returns a one-time webhook secret. The setup screen displays it once until dismissed or navigation; it is not placed in local storage. Retrying an idempotent creation may return connection metadata without the original secret. Store the first response in a deployment secret manager. Real webhook setup remains a separate operator action against `/v1/telegram/inbox/{connection_id}/webhook` on a configured public HTTPS backend origin. Manual imports do not verify Telegram transport.

## Checks

```sh
node --check web/inbox/server.mjs
node --check web/inbox/app.js
node --test web/inbox/server.test.mjs
```

Optional browser test uses the existing parent workspace's Playwright installation and an already installed browser; it installs nothing:

```sh
node --test web/inbox/browser.test.mjs
```

Set `INBOX_BROWSER_EXECUTABLE` to an existing Chromium/headless-shell executable if Playwright's expected browser path differs. The test uses synthetic fixtures in a mock backend on `127.0.0.1:3309`; no fixture appears in the running app or a persistent database. It checks empty state, login/session protection, setup, exact raw JSON bytes, untrusted text, item history, mobile overflow, 204 status updates, and viewer controls.

## Unfinished scope

Telegram transport remains `unverified`. A webhook receipt by itself does not prove bot identity or configuration. AI classification, summaries, tags, confidence, model/token/cost reporting, folders, routing and queued command processing are not implemented; items stay `pending_classification`. The website shows these limits. Search and source/kind/date filters operate on the loaded 100-item window, without pagination. Hashes and source/version/event history come from the API; the app does not invent processing results. No cloud deployment or real Telegram delivery is claimed by this source implementation.
