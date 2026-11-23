# Project notifications

Every project can send its events out of Rori to the places where you will
see them: **email**, **Telegram**, a **signed webhook** or an **API call**. A
project can have up to 20 channels, each with its own categories, frequency and
state, so a noisy or broken destination never delays another.

Channels are managed on the project page (**Notifications**) or through the
[API](#api). Everyone in the organization can see a project's channels; only an
administrator can add, test, pause or remove one, because a channel sends
project information outside the organization.

## Choosing what a channel receives

A channel subscribes to categories of events of its own project:

| Category | Examples |
| --- | --- |
| `approvals` | An approval is requested, approved or denied, including approvals for external actions |
| `attention` | A failed run or job, an exhausted provider, a budget threshold, an external action whose outcome is `unknown` |
| `security` | Incidents, quarantines, credential changes, rejected device receipts |
| `tasks` | Work, runs, jobs and device jobs starting or finishing; verified or completed external actions |
| `providers` | Model started or completed, routing changes |

A new channel starts with `approvals`, `attention` and `security`. Routine
`tasks` and `providers` traffic is opt-in. A channel starts at the current end
of the event log: it never replays history.

A message carries references, titles, event types and times. It never carries
prompts, model output, tool results, credentials or error text.

## The four kinds

### Email

Up to five recipients receive one plain-text message per batch. Email needs an
outgoing mail server, which the **deployment** provides; it is not a per-project
setting. Without `RORI_SMTP_HOST` the Email option is not offered.

| Setting | Meaning |
| --- | --- |
| `RORI_SMTP_HOST`, `RORI_SMTP_PORT` | The server (port default 587) |
| `RORI_SMTP_SECURITY` | `starttls` (default), `tls` (implicit TLS, usually port 465) or `none` (development only; refused in production) |
| `RORI_SMTP_USERNAME`, `RORI_SMTP_PASSWORD` / `RORI_SMTP_PASSWORD_FILE` | Optional login; set both or neither |
| `RORI_SMTP_FROM` | The sender, for example `Rori <rori@example.com>` |
| `MISSION_CONTROL_PUBLIC_URL` | The console address, used for the “Open in Rori” link |

Use a sender address your mail provider allows, and publish SPF/DKIM for its
domain, or messages will be filtered as spam. When network rules are enforced
the SMTP host must be on the allowed list.

### Telegram

Create a bot with [@BotFather](https://t.me/BotFather) and keep its token. Add
the bot to the chat or channel (as an administrator for a channel) and use the
numeric chat ID (`-100…` for channels and groups) or `@channelname`. Rori sends
plain text, never formatted text, so titles cannot inject markup. The bot token
is stored encrypted and is never shown again. Network rules must allow
`api.telegram.org`.

### Webhook

Rori sends a JSON `POST` signed with a secret it generates. **The secret is
shown once**, when the channel is created. Verify every request:

```text
Rori-Signature: v1=<hex HMAC-SHA256 of "<Rori-Timestamp>.<raw body>" with the secret>
Rori-Timestamp: <unix seconds>
Rori-Webhook-Id / Idempotency-Key: <delivery id>
```

```python
import hmac, hashlib, time

def valid(secret: str, timestamp: str, body: bytes, header: str) -> bool:
    if abs(time.time() - int(timestamp)) > 300:
        return False                      # reject replays
    expected = "v1=" + hmac.new(secret.encode(), f"{timestamp}.".encode() + body, hashlib.sha256).hexdigest()
    return hmac.compare_digest(expected, header)
```

### API call

Rori sends the same JSON body to your endpoint with `POST`, `PUT` or `PATCH`.
To authenticate, name one header (for example `Authorization` or `X-Api-Key`)
and give its value; the value is stored encrypted and sent only in that header.
Headers Rori manages (`Content-Type`, `Host`, `Idempotency-Key` and similar) cannot
be chosen. Redirects are never followed, so a credential cannot be forwarded to
another host.

### Webhook and API-call body

```json
{
  "id": "<channel id>_<last event id>",
  "organization_id": "…",
  "sent_at": "2026-11-11T09:05:00Z",
  "project": { "id": "…", "ref": "PRJ-003", "title": "Billing" },
  "channel": { "id": "…", "ref": "NCH-001", "name": "On-call", "kind": "webhook" },
  "summary": "[Rori] PRJ-003 Billing: 2 new events (approvals, attention)",
  "link": "https://rori.example.com/projects/…",
  "events": [
    { "id": 41, "type": "approval.requested", "category": "approvals", "outcome": "requested",
      "actor": "agent:JOB-4", "created_at": "…", "job_ref": "JOB-4" }
  ]
}
```

A **test** message has `"test": true` and an empty event list.

## Delivery guarantees

- **At least once, in order.** Events are delivered in log order. A batch of up
  to 20 events goes in one message. After a successful delivery the channel's
  cursor moves past the batch; after a failure it does not, so the same events
  are retried. Receivers should treat `id` / `Idempotency-Key` as the identity
  of a delivery and ignore one they have already processed. A crash between
  sending and recording can repeat a message.
- **Frequency.** Each channel waits a minimum interval between messages
  (default: email 5 minutes, Telegram 1 minute, webhook and API call none).
  Events that arrive in between are combined into the next message.
- **Backoff.** A failed delivery is retried after 10 seconds, doubling up to
  one hour, until it succeeds. The channel shows `Failing` and the last status
  (`HTTP 502`, `telegram refused: …`, `email failed: …`). Fix the destination
  and the next retry delivers the backlog, or use **Send test**.
- **Pause and resume.** A paused channel keeps its cursor; resuming delivers
  what happened while it was paused.
- **One sender at a time.** A channel is leased before it is read, so several
  Rori instances never send the same batch twice at the same time.
- **Not a pager.** Delivery runs every 15 seconds. Do not depend on it for
  sub-minute alerting.

## Security

- Only administrators change channels; the API refuses everyone else.
- Webhook and API destinations must be `https` (plain `http` only to
  `localhost`), without credentials in the URL. Every request goes through the
  organization's network rules and the connection-time check that refuses
  private and loopback addresses, so a channel cannot be pointed at internal
  services. When network rules are enforced, add the destination host (and
  `api.telegram.org`, and the SMTP host) to the allowed hosts first.
- Secrets (bot token, webhook signing key, API credential) are encrypted with
  the vault, bound to the channel, never returned by the API and never logged.
  Rori shows no error text that could contain one.
- Email addresses are validated as plain addresses and the subject is encoded,
  so event titles cannot add headers or recipients.
- Event titles come from people and agents. They appear in messages as plain
  text; do not render them as HTML in a receiver.

## API

All routes are under `/v1/projects/{project}/notification-channels` (the project
ID or its `PRJ-` reference).

| Method and path | Who | Purpose |
| --- | --- | --- |
| `GET` | any role | Channels (no secrets), the kinds this installation supports, categories and defaults |
| `POST` | admin | Create: `kind`, `name`, `config`, optional `secret`, `categories`, `min_interval_seconds`. A webhook response includes `secret` once |
| `PATCH …/{channel}` | admin | Change `name`, `categories`, `status` (`active`/`paused`) or `min_interval_seconds` |
| `DELETE …/{channel}` | admin | Remove the channel and its encrypted secret |
| `POST …/{channel}/test` | admin | Send one test message now; returns `{ "ok": …, "status": … }` |

`config` by kind: email `{"recipients": […]}`; Telegram `{"chat_id": "…"}` with
`secret` the bot token; webhook `{"url": "…"}`; API call `{"url": "…", "method":
"POST", "header_name": "Authorization"}` with `secret` the header value.

Channel changes are recorded in the audit log (`notification_channel.created`,
`.updated`, `.deleted`).

## Troubleshooting

| Symptom | Likely cause |
| --- | --- |
| No Email option | `RORI_SMTP_HOST` is not set on the API service |
| `blocked by network rules` | Network rules are enforced and the destination host is not allowed |
| Telegram `chat not found` or `bot was blocked` | Wrong chat ID, the bot is not in the chat, or the user blocked it |
| `HTTP 401` / `403` | The endpoint rejected the signature or credential |
| Nothing arrives and the channel is `Active` | No event of a chosen category has happened since the channel was created |
| Messages arrive late | The channel's minimum interval, or backoff after failures |
