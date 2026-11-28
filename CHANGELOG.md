# Changelog

Notable changes to Rori are recorded here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/). Rori is pre-1.0:
APIs, settings and database schemas may change between minor versions, and the
[operator guide](docs/operator-guide.md) describes each upgrade step.

## [Unreleased]

Changes since the 0.2.3 snapshot of 26 October 2026. The console is at 0.2.38.

### Added

- Verified external actions: agents create tickets and refund Stripe payments
  through [AgentReconcile](agentreconcile), which confirms each effect with the
  provider. Every action is journalled before it is sent and needs an exact
  human approval.
- Governed MCP calls to tools an administrator reviewed and pinned, and
  read-only GitHub access for specialists.
- Multi-tenant administration: platform administrators, per-tenant limits,
  suspension and read-only project sharing between organizations.
- Project notifications by email, Telegram, webhook and API call.
- An agent firewall that screens external agent reports and MCP tool
  descriptions before a model sees them.
- CyberGuard: detection, investigation and approved responses to attacks, with
  a collector agent, a console page and a separate operator site.
- Telegram Inbox pilot with a polling bot, tags, search and Markdown export.
- Scientist Lab 0.3.0 with an article editor, project files and a bibliography,
  backed by new science endpoints in the API.
- Storefront fulfillment and verified execution for project applications.
- Creating projects from Project Overview in the console.
- Open-source repository files: the Apache 2.0 license, a contributing guide,
  a security policy, a code of conduct, issue forms, a pull request template,
  grouped weekly Dependabot updates, a [support guide](SUPPORT.md) and this
  changelog.
- Documentation: a README with screenshots and diagrams, the
  [production roadmap](docs/production-roadmap.md), the
  [architecture atlas](docs/architecture/README.md) and the
  [projects overview](docs/projects/README.md).

### Changed

- Commands and settings use the Rori name (`rori`, `rorid`, `RORI_*`).
  Settings still supplied as `JARVIS_*` keep working and are reported in the
  log. See [upgrading from JARVIS names](docs/operator-guide.md#upgrading-from-jarvis-names).
- The console sidebar has 20 entries with tabs instead of 65 links. The demo
  data path is gone, and data disclaimers sit in each page header.
- Console polling backs off, cancels stale requests and pauses in hidden tabs.

### Security

- In production, the data store refuses any call that does not name an
  organization, and tests check tenant isolation on every migrated table.
- Failed sign-ins are rate-limited before any database work.
- The console sends baseline browser security headers.
- Outbound connections are pinned to addresses checked as public, and
  quarantine actions are limited to their own organization.
- Personal names were removed from prompts, seed data and examples.
- Next.js is upgraded to 16.4.6, which fixes seven moderate advisories.

### Fixed

- Restores that contain failed sign-ins now pass the restore checker.
- Scientist Lab article saves, builds, exports and DOI lookups.
- The connector keeps private paths outside canonical workspaces, holds agent
  handoffs to the validated report schema, and reports expired OAuth sessions
  as sign-in blockers.
- Scoped outbound HTTP connection pools are released after use.

## [0.2.3] - 2026-10-26

The first version published to GitHub: an unreviewed snapshot of the local
installation, made while the product was being renamed from JARVIS to Rori. It
is not a release.

[Unreleased]: https://github.com/OlegGitH/Rori/compare/b24be7c...main
[0.2.3]: https://github.com/OlegGitH/Rori/tree/b24be7c
