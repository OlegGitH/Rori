# Governance

Rori is a young project with one maintainer, [@OlegGitH](https://github.com/OlegGitH).
This page says how decisions are made today and how you can take part in them.

## How decisions are made

- **Small changes** are decided in the pull request.
- **Larger changes** start as an issue: what the problem is, what you propose, and
  what it means for safety. The maintainer decides after an open discussion and
  writes the reason in the issue.
- **Changes to the safety model** (approvals, grants, budgets, the action journal,
  tenant isolation, the device protocol) stay open for comments for at least seven
  days, unless they fix a vulnerability.

The [rules that protect the safety model](CONTRIBUTING.md#rules-that-protect-the-safety-model)
apply to everyone, the maintainer included.

## Becoming a maintainer

After several good contributions, in code, reviews, documentation or helping other
users, the maintainer may invite you to review pull requests, and later to merge
them. You can also ask. With three or more maintainers, decisions move to a majority
of maintainers, and this page is updated.

A maintainer who has been inactive for six months moves to an emeritus list and can
come back by asking.

## Releases

Rori uses [semantic versioning](https://semver.org). Before 1.0, a minor version may
contain breaking changes, and the [changelog](CHANGELOG.md) names them. A release is
a tag on `main` with green checks.

## What stays open

Everything in this repository is under the [Apache License 2.0](LICENSE), and
contributions are accepted under the same licence. You keep the copyright to your
work, and there is no agreement to sign. The maintainer may build commercial products
around Rori, and so may you.

The licence covers the code and not the name. Please do not present a modified
version as the official Rori, and give a fork its own name.
