# Telegram Inbox: the first income experiment

Forward a useful Telegram message, find it later with its source and edit history, and export it into your work.

This experiment deliberately starts with a small product: a real polling bot, reliable text/caption intake, manual tags, keyword search over the entire collection and Markdown export. Automatic classification, folder routing, media downloads, bot replies, consumer Telegram login and payments are outside this version.

## Open the workspace

- Inbox: http://127.0.0.1:3300
- IncomeManager evidence: http://127.0.0.1:3500/experiments
- Rori project: http://127.0.0.1:3000/projects/da4ec734a43134907365d0b59dd0c65a

These addresses work on this computer. Before inviting remote testers, provide an authenticated HTTPS Inbox deployment and individual Rori accounts. Do not expose an unauthenticated API or share the owner token. Shared production hardening and paid-release work are additional to the estimated **40–80 focused development hours**. That estimate is not measured effort or a delivery guarantee.

## Create your bot with BotFather

1. Open Telegram and find the verified [@BotFather](https://t.me/BotFather).
2. Send `/newbot`. Choose a display name and an available username ending in `bot`.
3. Copy the issued token privately. Do not paste it into chat, commit it or include it in screenshots. If exposed, revoke it in BotFather.
4. Open your new bot, tap **Start**, then send a short setup message.
5. Obtain your numeric sender and chat IDs privately through Telegram’s [getUpdates](https://core.telegram.org/bots/api#getupdates). Use your bot only; stop any existing poller first. Inspect `message.from.id` and `message.chat.id`. For a private chat, these are usually identical. Do not request a higher offset during discovery: that acknowledges earlier updates.
6. Open Inbox → **Connections**. Save a connection with your user ID AND receiving chat ID. For a channel, use the explicitly allowed channel ID instead. A restriction on forwarded source channels does not grant permission to send.
7. Paste the token into that connection’s password field. Choose **Verify & save**. Rori calls `getMe` and stores encrypted token bytes bound to this connection. The token is cleared from the form and is never returned in lists.
8. Choose **Test connection**. If an existing webhook is reported, resolve it deliberately in its original configuration. Rori never removes it or discards pending updates.
9. Explicitly choose **Enable polling**. Keep PostgreSQL and the Rori API running; its background collector performs polling. Keep the Temporal worker running for other Rori tasks. If organization egress enforcement is enabled, allow `api.telegram.org` explicitly.
10. Forward a permitted message. Check Latest after roughly 15–30 seconds. Open it, verify the source/history, add a tag, search for it, then download Markdown. A successful identity test alone does not prove delivery.

Polling is outbound to the fixed Telegram API and needs no public webhook for this local setup. It only uses `getMe`, `getWebhookInfo` and `getUpdates`; no automatic Telegram messages are sent. Telegram keeps uncollected updates for a limited period, so this tool is not a permanent backup of Telegram itself. Official reference: [Telegram Bot API](https://core.telegram.org/bots/api).

## What is saved

Each delivered message keeps an opaque record ID, source metadata when supplied, original raw update bytes and hashes, edit versions and append-only events. Missing/hidden source URLs are shown as unavailable. Media metadata and captions may be saved; media files are not downloaded. Legacy records may lack the newer provenance fields.

Tags are manual, normalized and limited to twelve. Saving a tag edit binds it to the source version and annotation revision you viewed; a concurrent source/tag change produces a conflict instead of silently overwriting work. Search uses PostgreSQL keyword and literal substring matching, with tag, source and UTC received-date filters, plus cursor pagination beyond the original hundred-item limit.

Markdown exports are frozen database records with a content hash and source-version manifest. Source content is rendered as indented code, which keeps untrusted HTML and remote image syntax inert in normal Markdown renderers. A retry with the same operation key retrieves the same export; subsequent source edits do not alter it. Exports are bounded to fifty messages, two hundred versions per message and 4 MiB; narrow the selection if a limit is reached.

## Shared workspace and consent

Organization members share this Inbox. Enrolling testers does not isolate their messages or create Telegram-user accounts. Use separate organizations when separate private workspaces are required. Tell testers who can read the collection and obtain permission before forwarding other people’s messages. Use participant aliases; keep private interview notes in a restricted location and record only a suitable evidence reference. Current records are retained in PostgreSQL and backups; self-service erasure/retention and consumer authentication need further paid-release work.

Administrators manage source policies and bot credentials. Operators can tag, export and record experiment evidence. Viewers can read and search. Personal browser sessions are revalidated on every request; automation credentials cannot sign in to Inbox. Model/Alien credentials cannot create interview evidence, enroll testers or start the pilot.

## Your five validation interviews

The owner conducts the interviews. Nothing is sent automatically. Recruit five people who frequently save Telegram messages; do not count a friendly promise as proof of demand.

Suggested invitation, for you to send yourself:

> I’m testing a small way to find useful Telegram messages with their original context and export them into work. Could we spend 20 minutes looking at how you save and retrieve messages today? There is no purchase commitment. Please show only material you are comfortable sharing.

For each interview:

1. Ask what they last saved and what they intended to do with it.
2. Ask them to retrieve an older example using their current workflow. Observe the steps; do not demonstrate Inbox first.
3. Ask when this last went wrong: what was missing, how often it happens, time lost, and what workaround they used.
4. Ask where they needed the information next: a document, research note, task or another tool.
5. Test the smallest relevant flow only after observing their existing approach. Ask them to forward, retrieve, inspect the source and export without coaching. Record task failures as well as successes.
6. Ask what would prevent them using it next week. A statement of willingness to pay is not a sale.
7. Confirm consent to retain the notes and a participant alias. Record the interview date, concrete Saved Messages gap, observed behavior, and evidence reference in **Income experiment**.

Use aliases consistently: the interview count is distinct owner-recorded aliases, not an independently verified participant count. Repeated notes for one person count once. Do not create sample interviews in the real ledger. Choose one recurring, evidence-backed problem after reviewing all five interviews; if no meaningful problem emerges, stop or revise the offer.

## Two-week pilot

1. Invite three consenting testers as separate active Rori members, excluding the experiment owner. Give them individual expiring personal tokens and the authenticated HTTPS Inbox address.
2. Explain the shared-workspace boundary, manual tagging, text-only limitations and export behavior. Agree on what they may forward.
3. Enroll their Rori user IDs and aliases, record consent, connect a healthy polling bot and record the problem you selected.
4. **Start the two-week pilot** freezes the start and problem. The backend requires five interview aliases, three active consenting testers and a successful bot poll within the preceding minute.
5. The first week is `[start, start+7 days)` and the second `[start+7 days, start+14 days)`. Each of three testers must perform a meaningful authenticated action in BOTH windows: open a message, find a matching keyword result, edit tags or export a message.
6. Only polling-delivered messages qualify. Fixtures, legacy webhook deliveries, owner actions and automation identities do not satisfy the target. Enrolling a tester does not create usage; inactive memberships are excluded. Fourteen days must actually elapse.
7. Record focused minutes, actual PLN cash expenses and a receipt/reference. Cash amounts use grosz internally. Unrecorded costs are displayed as unknown, not zero. These are owner-recorded costs, not an imported invoice ledger or a complete allocation of shared infrastructure.
8. Review failures and losses as well as repeat use. If fewer than three testers return in both weeks, do not add payments merely to meet a deadline. Interview non-returners and decide whether to narrow, change or stop the experiment.

IncomeManager → **Income experiments** displays the linked evidence, effort and costs from PostgreSQL. The planned 40–80 hours is separate from actual logged minutes. No earnings are forecast as measured results.

## Monetization gate

After repeat use, Telegram Stars is a separate implementation and release. Telegram digital goods/services require the applicable Stars flow; see [official Stars payments](https://core.telegram.org/bots/payments-stars). This build does not issue invoices, process payment updates, charge anyone or infer paying users from retention.

Before charging, implement product/price disclosure, XTR invoices, pre-checkout and successful-payment validation, idempotent entitlements, refund/support handling, verified charge receipts, terms/privacy and a deletion policy. Certify public deployment and restore procedures. The monetary milestone is **three actual paying users**, supported by verified payment records—not three testers, three interviews or three promises.

## Reliability and operations

Polling has a thirty-second database lease per connection, configuration revision fencing and an offset persisted atomically with each source record or minimal rejection receipt. Multiple workers cannot claim the same active lease. A crash before commit leaves the offset unchanged; a crash after commit resumes at the saved offset. Duplicate updates reuse durable receipts. Unauthorized/unsupported updates keep a minimal hash/reason record, not their private content, before advancing.

Transient transport failures wait and retry; Telegram throttling respects its retry delay. Revoked credentials or conflicting polling/webhook mode disable the transport. Disable polling without decrypting credentials; saved data remains intact. Disable the source to fence an in-flight collector. Re-enabling a source does not implicitly re-enable polling.

Migration 50 upgrades legacy pending items to manually saved items with a migration event, retaining their source history and old command records. New manual intake does not schedule an unimplemented AI classifier. Schema changes run through the dedicated migration command, never during HTTP requests.

Back up PostgreSQL and the existing vault/KMS key configuration together. Encrypted bot secrets require the same supported key access as existing vault records. Test restore in an isolated database. Local integration tests use a separate database and fake Telegram responses; they do not prove your bot, public hosting, customer demand, two-week retention or payment readiness.
