# Getting help with Rori

Rori is maintained on a best-effort basis. There is no paid
support and no guaranteed response time.

## Before you ask

1. Run `make status` (an alias for `make doctor`). It checks every service and
   endpoint and often names the problem.
2. Read `make logs`, which follows the API and workflow-worker logs.
3. Look in the [operator guide](docs/operator-guide.md) and the
   [documentation index](docs/README.md). The same documentation is built into
   the console under **Settings → Docs**.
4. Search the [existing issues](https://github.com/OlegGitH/Rori/issues?q=is%3Aissue).

## Where to ask

| You want to | Do this |
| --- | --- |
| Ask a question, or show what you built | Start a [discussion](https://github.com/OlegGitH/Rori/discussions) |
| Report a bug | Open a [bug report](https://github.com/OlegGitH/Rori/issues/new?template=bug_report.yml) |
| Suggest a feature or a change | Open a [feature request](https://github.com/OlegGitH/Rori/issues/new?template=feature_request.yml) |
| Report a vulnerability | Report it **privately**, as described in [SECURITY.md](SECURITY.md). Never in a public issue |
| Contribute a fix | Read [CONTRIBUTING.md](CONTRIBUTING.md) |

## What to include

- The commit you run (`git rev-parse --short HEAD`) and the console version
  from `web/package.json`.
- How you run Rori: `setup.sh` on one host, remote access over Tailscale, or
  something else, with the operating system.
- What you expected, what happened, and the steps that make it happen again.
- The relevant part of `make status` and `make logs`.

Remove credentials, tokens, `.env` contents and personal data first. Logs can
contain organization names, prompts and hostnames, so read them before you paste.
