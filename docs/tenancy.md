# Tenants, roles and shared projects

Rori runs many organizations (tenants) on one installation. Each organization's
data is separated by the database itself (row-level security, forced even for the
table owner), so one tenant cannot read another's rows even through a bug in the
application. This page covers who manages tenants, what each role can do, how a
project is shown to a second tenant, and how to go live.

## Two levels of administrator

| Level | Who | Can |
| --- | --- | --- |
| **Platform administrator** | The person running the installation | Create, rename, limit, suspend and reactivate organizations; issue a first sign-in token; decide which projects other organizations see; add or remove platform administrators |
| **Organization administrator** | One tenant's admin | Run that tenant: users and roles, settings, credentials, egress rules, notification channels |

Being an organization administrator never grants the platform level. A platform
administrator must **also** hold the `admin` role and permission in their own
organization, and must use a personal token or a verified sign-in session; service
tokens and external agents are refused.

### Becoming a platform administrator

1. Create the person's account (Users page, or as the first administrator of a
   new organization).
2. List their email in `RORI_PLATFORM_ADMIN_EMAILS` (comma separated) and restart
   the API. Startup promotes every listed address that already has an account and
   logs `platform.admin_has_no_account` for the rest. It is safe to repeat.
3. Later, any platform administrator can add or remove others on the **Tenants**
   page. The last platform administrator cannot be removed.

The bootstrap `RORI_API_TOKEN` also counts as platform access. It is disabled in
production, so production needs at least one listed email.

## Creating a tenant

**Tenants → New organization**, or `POST /v1/platform/organizations`:

- `name`, `slug` (2–63 lowercase letters, digits or hyphens, unique),
  `admin_name`, `admin_email`, optional `max_users` and `max_projects`
  (`0` = unlimited).
- Rori creates the organization and its first administrator (or reuses the
  account if the email already exists) and returns a **one-time sign-in token**
  valid for 7 days. Send it privately. Only its hash is stored.
- Lost it? **Manage → Issue token** (`POST …/{id}/onboarding-token`) issues a new
  one for any active administrator of that organization.

## Limits and suspension

- `max_users` counts active and pending members; `max_projects` counts projects
  that are not archived. Creating beyond the limit answers `409` with the limit.
  Lowering a limit never removes anyone; it only blocks new ones.
- **Suspend** locks the organization out immediately: every token and session of
  that tenant is refused, background work for it stops, and shared projects
  disappear from other tenants. Reactivate to restore everything unchanged. You
  cannot suspend the organization you are signed in to.
- Every change is written to the affected organization's own audit history.

## Which project shows on which tenant

A project belongs to exactly one organization. To show it to another one, a
platform administrator **shares** it (Tenants → Which project shows on which
tenant, or `POST /v1/platform/grants`).

The other organization gets a read-only card on **Shared Projects**
(`GET /v1/shared-projects`): title, reference, description, status, development
and deployment stage, version, application link and the sharing organization's
name. It never receives tasks, runs, repository or log links, owner, costs,
credentials or any row of the source organization, and cannot change anything.
This is a projection produced inside the database; the isolation rules are not
loosened. Stopping a share, archiving the project, or suspending either
organization removes it at once. A project can be shown to many organizations,
once each.

## Roles inside an organization

Three fixed roles: **administrator**, **operator**, **viewer**. The Users page
shows the exact table, produced by asking the same authorization code the API
enforces (`GET /v1/roles`), so it cannot drift from reality. They are fixed on
purpose: a custom permission editor would be a second rule set to keep consistent
with the first. Personal and service tokens can be narrowed with scopes, never
widened beyond the role.

## What is shared between tenants

Every table holds one tenant's rows under forced row-level security, except:

- the identity registry (`users`, `organizations`, `organization_memberships`),
  which sign-in reads before a tenant is known;
- platform data (`platform_admins`, `project_grants`) and refused sign-ins
  (`auth_failures`), which tenants reach only through narrow database functions
  that filter by organization;
- signed identity-provider deliveries (`identity_webhook_events`);
- the world radar reference data (`radar_domains`, `radar_events`,
  `radar_forecasts` and the other tables of migration 00011), which is the same
  for everyone and read-only to the API.

In production the API and worker also refuse any database call that names no
organization (`RORI_TENANCY_STRICT`, on by default there). Without it, code
that forgot to set a tenant would quietly use the bootstrap organization; with
it, the call fails and the log shows `organization context is required`. Runs
and computer jobs started before tenancy existed still belong to the bootstrap
organization explicitly. Setting `RORI_TENANCY_STRICT=false` restores the old
fallback while a failing path is fixed.

An integration test checks every migrated table against this list, so a new
table without tenant isolation fails CI until it is isolated or deliberately
added here. Rate limits apply per user and per organization, and PDF builds
allow one at a time per organization, so a busy tenant slows only itself.

## Going live checklist

1. Set `RORI_PLATFORM_ADMIN_EMAILS` and confirm the log line
   `platform.admins_seeded … granted=1`.
2. Production: bootstrap token off, personal tokens or WorkOS sign-in on
   ([security and authority](security-and-authority.md)). Leave
   `RORI_TENANCY_STRICT` unset (on) and confirm the log line `tenancy.strict`.
3. Create each tenant, set limits, hand over the first token.
4. Share only the projects each tenant should see, then sign in as that tenant's
   administrator and open **Shared Projects** to check what they see.
5. Test suspension on a throwaway tenant before you need it.

## Not included

- Self-service sign-up, billing and plan enforcement beyond the two numeric limits.
- Custom roles or per-project roles inside one organization: members of an
  organization see all of that organization's projects.
- Cross-tenant write access or shared tasks; sharing is read-only by design.
- Sending the first token by email; the platform administrator delivers it.
- One Scientist Lab deployment serves one research project (`SCIENCE_PROJECT_ID`);
  each tenant's lab is a separate deployment pointed at that tenant's project.

## API summary

| Route | Who |
| --- | --- |
| `GET/POST /v1/platform/organizations`, `PATCH …/{id}`, `POST …/{id}/onboarding-token`, `GET …/{id}/projects` | platform administrator |
| `GET/POST /v1/platform/grants`, `DELETE …/{id}` | platform administrator |
| `GET/POST /v1/platform/admins`, `DELETE …/{user_id}` | platform administrator |
| `GET /v1/organization` (own limits and usage), `GET /v1/shared-projects`, `GET /v1/roles` | any signed-in member |
