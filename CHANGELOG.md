# Changelog

Notable changes to Rori. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/). Rori is pre-1.0: APIs,
settings and database schemas may change between minor versions. The
[operator guide](docs/operator-guide.md#upgrade) describes how to upgrade.

## [Unreleased]

## [0.3.0] - 2026-12-28

The first public release. Building it from source needs Go 1.26.

### Removed

Rori is now only the control plane. These parts were moved out of this repository:

- The bundled example applications and companion services, with their API routes,
  settings and tools. An upgraded database keeps their tables and data.
- Internal planning documents. The guides were rewritten and reduced from about 60
  files to 14 and an index.

Back up before you upgrade an installation that used any of these.

### Added

- Local models for every role, through a server such as Ollama (experimental). See
  [local models](docs/model-providers.md#local-models).
- Licence texts of all third-party software, in the repository, images and releases.
- A demo that needs no API key: `make demo`. It uses a simulated model.
- Calls to MCP tools that an administrator reviewed and pinned, journalled and
  approved, and read-only GitHub access for specialists.
- Several organizations on one installation, with limits, suspension and read-only
  project sharing.
- Project notifications by email, Telegram, signed webhook and API call.
- Screening of external agent reports and MCP tool descriptions before a model sees
  them.
- Creating projects from the project gallery.
- The Apache 2.0 license, a contributing guide, a security policy, a code of conduct
  and issue forms.

### Changed

- Commands and settings use the Rori name. Rori was called JARVIS, and some
  identifiers keep the old name because stored data and installed agents depend on
  them. See [names that still say jarvis](docs/operator-guide.md#names-that-still-say-jarvis).
- The computer agent resolves a bare name in its command allowlist through a trusted
  `PATH`, and accepts a path only if that exact absolute path is listed. Before, any
  path that ended in an allowed name was accepted.
- The console has fewer sidebar entries, with tabs inside each area, and no longer
  shows demonstration data when the backend is unavailable.
- The console polls less often during an outage and stops in hidden tabs.

### Security

- Only an administrator can change a tool policy or contain an access token. Before,
  an operator could remove the approval step from a pinned MCP tool.
- Releasing a quarantined MCP tool that had no policy restores the approval step.
- The approval page and the home page show the exact command or request and its full
  hash, and refuse an approval when it is missing.
- A command that reaches its timeout is stopped together with its process group.
- In production mode, the data store refuses a call that names no organization.
- Failed sign-ins are limited before any database work.
- The console sends a Content Security Policy and other browser security headers.
- Outbound connections go only to addresses that were checked as public.
- Next.js was upgraded to 16.4.6, which fixes seven moderate advisories.

### Fixed

- The console can launch a mission with a provider that is configured but was not tested
  there, such as a key in `.env`, a local model or the demo.
- The console shows the reason of a refused request as a sentence, not as raw JSON.
- Backups that contain failed sign-ins now pass the restore check.
- The connector refuses private paths inside a workspace and reports expired OAuth
  sessions as sign-in problems.
- Connection pools of short-lived outbound clients are released after use.

[Unreleased]: https://github.com/OlegGitH/Rori/compare/v0.3.0...HEAD
[0.3.0]: https://github.com/OlegGitH/Rori/releases/tag/v0.3.0
