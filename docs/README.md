# Rori documentation

Rori is a self-hosted control plane for AI agents. It plans work, runs it
durably, has a separate critic review it, and asks a person before an agent runs
a command on a computer. New here? Read [getting started](getting-started.md).

## Use Rori

| Guide | What it covers |
| --- | --- |
| [Getting started](getting-started.md) | The demo, installation, a first run and a first approved command |
| [Web console](web-console.md) | Projects, work, runs, queues, approvals, history, scans and the phone view |
| [Model providers and budgets](model-providers.md) | Keys, routes, fallbacks, the model steward and spending limits |
| [Computer agents](computer-agents.md) | Connect a macOS, Linux or Windows computer |
| [Alien agents](alien-agents.md) | Give Codex, Claude Code, Gemini CLI or another client a scoped task |
| [Notifications](notifications.md) | Email, Telegram, signed webhooks and API calls |

## Operate Rori

| Guide | What it covers |
| --- | --- |
| [Operator guide](operator-guide.md) | Configuration, users, remote access, backup, restore, upgrades and diagnosis |
| [Organizations and roles](tenancy.md) | Tenants, limits, roles and shared projects |
| [Security and authority](security-and-authority.md) | Identities, credentials, approvals, runtime protections and limits |
| [Threat model](threat-model.md) | Trust boundaries, threats and controls |

## Understand and extend Rori

| Guide | What it covers |
| --- | --- |
| [Architecture](architecture.md) | Processes, data model, state machines and trust boundaries |
| [Execution and recovery](execution-and-recovery.md) | Workflows, checkpoints, retries, tools and external actions |
| [API and clients](api-and-clients.md) | HTTP routes, the CLI and the device protocol |
| [Testing](testing.md) | Test layers and how to run them |

## Status labels

The console labels each screen by where its data comes from:

- **Operational**: backed by an API and enforced by the running code.
- **Derived**: calculated from saved records.
- **Demonstration**: fixed example data.
- **Planned**: not built yet.

A label describes the code. It is not a security certification.
