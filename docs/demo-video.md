# Rori Demo Video

The automated demo records the real local application at 1280×720. It signs in,
then presents Mission Control, Agent Fleet, Computer Agents, Authority,
Approvals, Security, Replay, Audit, and the Credential Vault. It does not create,
approve, revoke, or dispatch any records.

## Record again

Install the isolated recording dependency once:

```sh
mkdir -p .paro/demo-tools
npm install --prefix .paro/demo-tools --no-audit --no-fund playwright@1.55.0
.paro/demo-tools/node_modules/.bin/playwright install chromium
```

Install the isolated neural voice and video renderer once:

```sh
/usr/local/bin/python3.13 -m venv .paro/tts-venv
.paro/tts-venv/bin/python -m pip install edge-tts==7.2.6
npm install --prefix .paro/demo-tools --no-audit --no-fund ffmpeg-static@5.2.0
```

Record against a running Rori console:

```sh
NODE_PATH="$PWD/.paro/demo-tools/node_modules" \
JARVIS_DEMO_TOKEN='<personal access token>' \
node scripts/record-demo.cjs
./scripts/render-demo-audio.sh
```

The renderer uses `en-US-GuyNeural` at `+28%`, which fits the narration inside
the 74-second recording. Select a different neural voice or rate with
`JARVIS_DEMO_VOICE` and `JARVIS_DEMO_VOICE_RATE`.

Outputs:

- `artifacts/demo/jarvis-demo.mp4` — narrated 720p H.264/AAC demo
- `artifacts/demo/jarvis-demo.webm` — silent 720p source recording
- `artifacts/demo/jarvis-demo-poster.png` — dashboard poster frame
- `artifacts/demo/jarvis-demo-narration.mp3` — neural narration track
- `artifacts/demo/jarvis-demo-captions.srt` — generated captions, also embedded in the MP4

## Suggested voice-over

> Rori is a secure control plane for autonomous AI agents. Mission Control
> shows live identities, missions, approvals, incidents, risk, and cost. Every
> agent has an owner, a passport, and explicit authority. Small computer agents
> connect over signed outbound HTTPS, pull durable jobs, and return verified
> receipts without receiving central credentials. The Authority Explorer shows
> what an agent can actually do. High-impact actions pause for approval with
> their evidence, risk, blast radius, and reversibility visible. Security teams
> can detect suspicious behavior, quarantine an identity, and reconstruct every
> step through black-box replay and immutable audit receipts. Provider secrets
> remain in the central vault. Rori lets agents reason freely while ensuring
> they can act only with authority they were explicitly granted.

The final rendered video uses the expanded, timing-aligned narration in
[`demo-narration.txt`](demo-narration.txt).
