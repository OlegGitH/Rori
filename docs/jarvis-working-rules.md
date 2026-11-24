# Rori working rules

Working rules are standing instructions you maintain for the agent team. They are saved in PostgreSQL for your organization, survive restarts, and travel with new Rori runs and Alien Agent claims. They are separate from the narrower rules saved in each project's context.

## Set the release rule

1. Sign in to Mission Control as an organization administrator.
2. Open **Settings → General → Rori working rules**.
3. Select **Set working rules**, then **Use release checklist**.
4. Keep **Require a version bump for delivered changes** and **Require verified redeployment after changes** enabled.
5. Adjust the standing instructions and select **Save working rules**.

The template says:

> Keep each project a separate application. After delivering a batch of changes, update the version and changelog, run relevant tests, and redeploy to the authorized target. Report the deployed version, website, logs and test evidence. If a check fails or deployment is blocked, show the blocker; never claim a successful release. Preserve project context so another worker can continue.

Your custom instructions can add conventions such as documenting changes, testing critical paths, recording costs, preserving checkpoints or requesting a review. Never put keys, tokens or passwords in working rules; authorized Alien Agents receive the text.

## What the version rule means

Use one semantic version change per **delivered release batch**, not per file edit, model response or retry:

| Change | Example |
|---|---|
| Fix or non-breaking maintenance | `1.2.3 → 1.2.4` |
| Compatible feature | `1.2.3 → 1.3.0` |
| Breaking change | `1.2.3 → 2.0.0` |
| Read-only research, a scan, or a duplicate delivery | No application version change |

Concurrent workers share the release batch. One release owner coordinates the bump; workers must not independently invent competing versions. Keep the application's version manifest, changelog and Rori project metadata consistent. This convention is an instruction; automatic release locking and manifest editing are not implemented here.

## What counts as a successful redeployment

An agent should report a release as verified only after it has evidence for:

- Relevant tests/build checks passing.
- Deployment to the configured, authorized environment completing.
- The target serving the intended build/version, rather than an old build or a login page.
- Health and a relevant smoke check passing.
- Stable links or records for the website, tests, build and deployment logs.

Show **implementation complete**, **deployment pending**, **deployment blocked**, **deployment failed**, or **deployment verified** in the handoff, as appropriate. These are reporting conventions, not newly introduced workflow states. A passing HTTP status by itself does not prove a deployment. A failed check must not be hidden by a success claim. If no deployment target or authority exists, save a checkpoint and report the blocker.

## Scope, authority and continuation

| Situation | Behavior |
|---|---|
| New native Rori run | Organization rules and project context are frozen in its configuration; executive and specialist instructions receive them |
| Existing native run, retry or restart | Its saved rules stay unchanged; editing Settings does not rewrite execution history |
| New Alien Agent assignment | Its initial context contains the organization rules |
| New or resumed Alien claim | The latest organization and project context revisions are pinned for that claim and recorded in its claim event |
| Active Alien lease | Its context is unchanged until a new claim; checkpoints and handoffs remain available |
| Project says “do not deploy” | That restriction remains binding; the agent reports deployment blocked |
| Operator or viewer | May read organization rules; only administrators may edit them |

Rules are **guidance, not authority grants or an automatic deployment pipeline**. They cannot unlock tools, expose credentials, accept decisions, bypass an approval or authorize cloud spending. This release does not parse free-text rules into guaranteed enforcement, independently verify external deployment claims, or prevent every inaccurate model answer. Human review and the existing tool/approval gateway remain necessary. Radar, Fly-Brain, Telegram and Investment Idea Lab remain separate applications.

## Persistence and concurrent editing

Every save creates an immutable rules revision and its audit event in one transaction. A save includes an expected base revision and stable operation key. Identical retries return the same saved revision; changed content under the same key or stale edits return a conflict. Cancel and reload a conflicted edit before saving against the latest revision.

Clearing the instructions and disabling both options creates an explicit new revision; it does not delete history. PostgreSQL forced row-level security keeps each organization's rules private. There is no model tool or Alien guest endpoint for changing organization rules.

## API and installation

- `GET /v1/settings/working-rules` reads the active revision. Version `0` means none has been saved.
- `PUT /v1/settings/working-rules` saves `{rules, bump_version, verify_deployment, base_version, operation_key}` as an administrator.
- New run configurations include `working_rules` and, when present, `project_context` with stable IDs and revision numbers.
- Alien task context includes `working_rules` and `working_rules_instructions`.

Run the dedicated migration command before starting the updated API and worker. Migration **00030** adds `organization_working_rules`; requests do not create its schema. Previous rules revisions and audit events cannot be updated or deleted.

## Example release handoff

```text
Project: World Future Radar
Changes: improved news-card layout
Version: 0.3.4 → 0.3.5
Tests: saved test report reference
Deployment target: configured Radar staging target
Deployment: VERIFIED, with build/version observation
Website: configured project URL
Logs: saved deployment record or log URL
Remaining issues: none observed in the stated checks
```

Use actual observed values and references. If a step was not performed, write that instead of copying the example's success state.

## Release 0.2.1

This maintenance release restores delivery of saved project context to native Rori runs and adds the organization-wide rules editor, immutable rules revisions, admin-only API and Alien claim snapshots. Existing workflow definitions and execution histories are retained. It does not introduce a deployment executor or certify the broader roadmap milestones.
