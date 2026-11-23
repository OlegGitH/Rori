# Hosting Rori and independent project tools

**Status: proposed deployment plan · Reviewed against the repository on 3 October 2026.**

For the full implementation sequence, provider/cost decision, migration, recovery and acceptance checks, use the [hosting rollout plan](hosting-rollout-plan.md).

## Recommended model

Keep Rori as the private place where you manage projects, agents, tasks, approvals and costs. Give each project its own website, deployment, access rules and data boundary. You can share one tool without sharing your Rori dashboard or the other tools.

Start private. Enable invitations or public access separately for each application when its access and data checks pass. A shared domain does not require shared hosting: each subdomain can point to a different provider, and a project can later move to its own product domain.

This guide prepares the hosting decision. It does not deploy infrastructure, register domains, change authentication or authorize hosting spend.

## Addresses and access

`example.com` below represents a domain you own. These addresses are examples, not live deployments; ownership of `jarvis.com` is not assumed.

| Address | Application | Initial access | What belongs here |
| --- | --- | --- | --- |
| `control.example.com` | Rori Mission Control | Private administrators and operators | Projects, tasks, agents, approvals, budgets and audit history |
| `futureradar.example.com` | World Future Radar | Private first; optional invited or public read-only edition | News, impact analysis, references and published reports |
| `flybrain.example.com` | Fly-Brain NeuroAI | Private or invited | Idea map and project workspace; initially browser-local data |
| `inbox.example.com` | Telegram Organizer | Private | Forwarded posts, tags, folders and latest-feed history |
| `cyberguard.example.com` | Rori CyberGuard | Private; optional public coverage summary per project policy | Protected assets, detection coverage, refused sign-ins, honeytokens, threat hypotheses and investigation assignments; no private evidence without sign-in |
| `agents.example.com` | Scoped agent gateway | Authenticated devices and approved external agents | Device/Alien Agent protocol endpoints, not the entire administration API |
| `example.com` | Optional landing page | Public | Product descriptions and links; no control-plane records |

An alternative such as `futureradar.your-jarvis-domain.com` works equally well. A later standalone domain can serve the same Radar deployment. Keep staging on separate addresses, with separate accounts, secrets and data.

## Architecture map

![Proposed hosting architecture: users enter each project directly; private Rori controls scoped work and receives status, while each project owns its data boundary.](/architecture/project-hosting-separation.svg)

Solid arrows show user requests and application data access. Dashed arrows show two-way, authenticated management traffic: Rori submits scoped jobs and receives status, results and usage. Each arrow describes a proposed connection; this is not a map of deployed cloud services.

## What exists and what needs separation

| Application | Present implementation | Hosting gap |
| --- | --- | --- |
| Rori | Go API and Temporal worker; Next.js console; PostgreSQL, Redis and Temporal infrastructure | Select hosting, secure remote access, separate app identities and prove restoration |
| Radar | Separate Next.js project, Dockerfile and Compose service on port 3100 | Still uses Rori's Go API and token identity; needs a bounded product API and independent access rules |
| Fly-Brain | Separate static app and Nginx container on port 3200 | Edits are stored in browser localStorage; no server-side collaboration, cloud persistence or app authentication |
| Telegram | Tracked project and proposed workflow | No standalone Telegram application/service was found; build it before deploying it |

The repository already contains Terraform for separate Cloud Run services and hostname routing. That is infrastructure preparation, not evidence of an existing cloud deployment or completed security certification.

For Fly-Brain, moving to a new address creates a new browser-storage origin. Export existing ideas to JSON before moving and import them afterward. Hosting the static files alone does not make ideas available on another computer or back them up centrally.

Fly-Brain saves the complete idea snapshot locally, including imported edits to built-in ideas. Older custom-idea records remain readable. An import replaces the current snapshot, so export first if you need to keep it; reload preserves the imported selection. Duplicate IDs and malformed tag/dependency arrays are rejected. This browser persistence is separate from Rori's PostgreSQL project and task history.

## What “separate” means

Use these boundaries even while keeping the source code in one repository:

| Boundary | First deployment | Later independent product |
| --- | --- | --- |
| Website | Own hostname, navigation and application identity | Own domain and branding if desired |
| Releases | Own build, image/version, health check and rollback | Own release cadence and team |
| Access | Own app membership and narrowly scoped sessions/API credentials | Own customers or identity configuration |
| Data | Own database role and logical database; isolated storage and backups | Own database instance and cloud project |
| Secrets | Only secrets required by that application | Independent key management and rotation |
| Hosting | Separate containers; shared server possible for a private pilot | Separate hosts/services when exposure or scale grows |
| Costs | App/project usage attribution and budgets | Independent infrastructure billing and provider accounts if needed |

Sharing a server or PostgreSQL instance saves money but shares outage and compromise risk. Database roles isolate application queries; they do not isolate the host administrator. Public-facing tools should move onto separate compute when practical.

Do not split into several source repositories just to obtain these boundaries. Build and deploy only the application that changed, with explicit API contracts and separate migration ownership. Do not use direct cross-application database queries.

## Access and identity rules

Separate addresses and cookies are only the first layer. Radar currently validates credentials against the general Rori identity endpoint; moving it to a subdomain does not automatically limit a user's API authority.

Before inviting anyone:

1. Store app access separately from organization membership. Access to Radar must not imply access to Mission Control, Fly-Brain or Telegram.
2. Enforce app membership, organization, project scope, permissions and token audience on the server. Hiding navigation is insufficient.
3. Keep browser cookies host-only and HTTP-only. Do not share an administrator session cookie across all subdomains. SSO may simplify sign-in, but each app still checks its own entitlement.
4. Enforce exact allowed origins for browser mutations. Sibling subdomains can be same-site, so SameSite cookies alone do not provide the whole CSRF boundary.
5. Use individual application service identities. Product clients must never receive a Rori administrator token, vault key or general database credentials.
6. Replace the local `1234` bootstrap token before remote hosting. Keep bootstrap authentication disabled in production.
7. Gate private sites at the edge and inside the application. Protect default provider URLs, preview deployments and direct origins as well as the custom hostname.
8. Reject unknown hostnames. The current Terraform default route points to the console; replace that behavior with a deny response before exposing the load balancer.

Cloudflare Access can define access policies per application and is a possible private-pilot front door. It supplements application authorization; it does not replace it. See [Cloudflare's application setup guide](https://developers.cloudflare.com/cloudflare-one/access-controls/applications/http-apps/).

Devices and Alien Agents need a separate protocol path, with their existing signed or scoped authentication, quotas and revocation. Do not make them bypass general access controls or expose the full control API to support their connection.

## Radar publication boundary

Choose one mode for each deployment:

| Mode | Reader access | Refresh and analysis |
| --- | --- | --- |
| Private | Owner or invited project team | Authorized operators, with project budgets |
| Invited product | App members only | Scoped requests under policy and budget |
| Public read-only | Published, sanitized catalog and reports | Private publishing workers; no anonymous model-triggering endpoint |

Public Radar must serve a deliberately published dataset through a narrow API or snapshot. Organization watchlists, draft reports, analysis context, credentials and private news remain outside that dataset. Refreshing or generating analysis is a privileged action and may spend tokens.

Published content should keep serving if Rori or its workers are offline. Display its last successful refresh time and disable new refresh requests honestly. Achieving this independence requires decoupling Radar's current request-time dependency on the shared API.

## How Rori manages separate tools

Rori should act through a small project connector, not through unrestricted access to each app's database or cloud account.

**Management request:** authenticated identity → project authority → policy/budget → approval where required → idempotent job → app connector → result and audit receipt.

This is the target enforcement contract; hosting a container does not prove every part is implemented. Each connector should expose only supported operations, such as reading health, requesting an approved refresh or deploying an approved release.

Each project board should show:

- Description, owner, access mode and hosting location.
- Website, repository, logs and deployment links.
- Development status, deployment status, version and image digest.
- Planned, running, completed and approval-waiting tasks.
- Orchestrator/worker identity, last successful check and last deployment.
- Tokens, estimated model cost and infrastructure cost as separate amounts.
- Real health and errors; unknown status must not appear healthy.

Some project links/status fields and usage reporting already exist. App entitlements, independent data boundaries and release connectors are additional work.

Use authenticated callbacks or read-only polling to update status. Correlate project, organization, task, run and release IDs. Callbacks need stable operation keys, bounded retries and duplicate handling. App workloads may use a governed provider gateway with app-scoped budgets; they must not inherit every provider credential stored in Rori.

## Hosting paths

### Option A: economical private pilot — recommended first

Run the always-on Rori API, worker, Temporal, PostgreSQL, Redis and console on a suitably sized VPS. Use separate containers, private service networking, off-server encrypted backups and a reverse proxy. Measure current memory/disk use before choosing a server size.

Use Caddy for hostname routing and automatic HTTPS; its [HTTPS documentation](https://caddyserver.com/docs/automatic-https) describes certificate issuance and renewal. Keep database, Redis and Temporal ports private.

Fly-Brain's static build can be hosted separately on Cloudflare Pages; configure its [custom domain](https://developers.cloudflare.com/pages/configuration/custom-domains/) and protect every serving URL if it is private. Radar needs its Next.js server/API path and cannot be hosted as static files without an explicit publishing redesign.

For the very first private deployment, Radar can run in a separate container on the same VPS. This provides release separation, but not independent host availability. Put public Radar on separate compute before treating it as an isolated public product.

This option minimizes initial infrastructure complexity. It requires an operator to patch the host and prove backup restoration. It does not meet the previously proposed managed HA/DR beta certification by itself.

### Option B: managed GCP — growth and certified beta target

Use separate Cloud Run services for the console and project web/API services. Continuous Temporal workers need an always-running worker deployment, such as the planned [Cloud Run worker pool](https://docs.cloud.google.com/run/docs/deploy-worker-pools), rather than a scale-to-zero HTTP service.

Retain the planned Cloud SQL, Redis, KMS, Secret Manager and Temporal Cloud boundaries. Use the existing `europe-west1` primary region. Pre-provision `europe-west4` DR only as part of the funded recovery plan and validate it through restore/failover drills.

Google recommends a global external Application Load Balancer for [Cloud Run custom domains](https://docs.cloud.google.com/run/docs/mapping-custom-domains). Route each hostname explicitly, restrict direct service ingress, and give each service a least-privilege identity.

Separate Terraform modules/state for the platform and each app will make moves and independent releases easier. A separate GCP project becomes appropriate when a tool needs independent billing, administrators or a stronger operational boundary.

### Cost decision

Prepare two concrete estimates before deployment: a measured VPS pilot and the managed GCP target. Include compute, storage, backups, egress, domain, identity seats, Temporal, Redis, database, load balancer and AI usage. Use [Cloud Run's current pricing](https://cloud.google.com/run/pricing) for its portion of the estimate; the full stack has other ongoing charges.

Always-on workers, databases and Redis do not become free when the websites are idle. Set separate project/model budgets and infrastructure alerts. Budget alerts notify; hard request/concurrency limits are what bound variable usage. No cost estimate or spending approval has been completed by this document.

## Step-by-step rollout

| Step | Work | Exit condition |
| --- | --- | --- |
| 1. Decide scope | Confirm owned domain, private/invited/public mode per tool, hosting option and monthly cap | Written application/access matrix and priced infrastructure plan |
| 2. Inventory and back up | Record current projects, credentials, data stores and versions; export Fly-Brain ideas | Restorable backup and verified exports; existing project IDs preserved |
| 3. Enforce boundaries | Add app entitlements/scopes, product APIs, service identities and isolated data roles | Negative access tests pass across two apps and two organizations |
| 4. Prepare releases | Independent CI builds, migration ownership, secrets, health/readiness and rollback contracts | One app can deploy without restarting another |
| 5. Deploy private core | Approved hosting; HTTPS, real authentication, private infrastructure and tested restore | Rori works remotely; devices/Alien Agents connect through scoped routes |
| 6. Host Fly-Brain | Independent static deployment and chosen access gate; export/import migration | Existing ideas retained; browser-only persistence clearly described |
| 7. Host Radar | Separate deployment and private product API; optional read-only publishing boundary | Private records inaccessible to public users; last published content survives control-plane outage |
| 8. Build Telegram | Separate app/backend and data store; authenticated ingestion/webhook, tagging and audited feed | Forwarded post is persisted, classified and visible only to authorized users |
| 9. Connect project boards | Website/repo/log links, health, release status, orchestration and usage callbacks | Dashboard reflects actual deployed versions and checks |
| 10. Expand selectively | Move only growing/public tools to independent managed hosting; certify recovery/security | Approved costs, isolation and recovery tests pass for the chosen exposure |

Managed deployment still pauses for explicit credentials and expected-spend approval. This small hosting plan does not bypass the broader SaaS beta release gates in the [beta hardening plan](private-saas-beta-hardening.md).

## Deployment registry to add

Create a typed application/deployment record rather than keeping endpoints in unstructured notes. This is a proposed data model, not a claim that the full registry exists today.

| Group | Fields |
| --- | --- |
| Identity | Organization ID, project ID, application ID, environment, owner |
| Exposure | Visibility, canonical hostname, allowed origins, identity audience, app access policy |
| Runtime | Frontend/backend service references, health endpoint, region, hosting provider |
| Release | Version, commit, image digest, migration version, deployment/rollback status |
| Data | Database/storage boundary, backup policy, last verified restore |
| Authority | Connector identity, permitted operations, credential reference, approval policy |
| Observability | Last check, result, logs URL, run/task correlation, tokens and cost attribution |

Store secret references only, not plaintext keys. Preserve a deployment history instead of overwriting release evidence.

## Acceptance checks before sharing

- A Radar-only member cannot open Rori records, use its vault, access another app, or run an ungranted operation. Revoking app membership removes access even if organization SSO remains valid.
- Public Radar exposes only the published dataset and cannot invoke paid refreshes. Cross-project and cross-organization identifiers return no private data.
- App/database service credentials cannot read another app's data. Storage, backup and restore boundaries match the declared application ownership.
- Exact-origin checks, host-only cookies and explicit host routing pass. Provider/default/preview URLs do not bypass the selected access gate.
- Deploying or rolling back Radar leaves Fly-Brain and Mission Control running. Published Radar content remains available during a Rori outage once its serving path is decoupled.
- Each project's data can be restored into an isolated environment. Fly-Brain origin changes preserve ideas through verified export/import until server-side persistence exists.
- Retried jobs and callbacks do not duplicate work, receipts or costs. Invalid or revoked connector credentials fail closed.
- Project boards show measured health and timestamps, actual versions, and separately labeled model estimates/infrastructure costs.

## Related guides

- [Architecture overview](architecture.md)
- [Operations and recovery](operations.md)
- [Security and authority](security-and-authority.md)
- [World Future Radar](world-future-radar.md)
- [Alien Agents](alien-agents.md)
- [Computer agents](computer-agents.md)
- [Private SaaS beta hardening](private-saas-beta-hardening.md)

## Control each website's sign-in requirement

In Mission Control, open **Project overview**, **Project Portfolio**, or a project's **Work board**. Use the **Website access → Require sign-in** switch. Only an administrator with administrator permission can change it.

1. Select the project whose website you want to control.
2. Leave **Require sign-in** on for a private website. This is the default.
3. To publish its public view, turn the switch off and confirm **Make website public**. Read the description of what will become visible first.
4. Open the website in a signed-out/private browser window to verify the result.
5. Turn the switch back on to require sign-in on the next request. Existing authenticated users remain signed in. Public content that visitors already downloaded cannot be recalled.

The setting is persisted in PostgreSQL, scoped to the organization, and recorded in the audit history. Concurrent edits use a version check; a stale edit is rejected rather than silently replacing another administrator's setting. If a managed website cannot load its access policy, it denies anonymous access.

### What public mode actually publishes

| Application | Public mode | Always protected |
| --- | --- | --- |
| Investment Idea Lab | Public introduction at `/` | Saved ideas/research, economic news analysis, market workspace, broker accounts, keys, balances, holdings, changes and all private APIs |
| World Future Radar | Public introduction at `/` | Saved news, analysis, reports, refresh actions and private API responses |
| Fly-Brain NeuroAI | The bundled research idea map and its static files | Private-mode page and files require a valid Rori identity for the configured project; revoked or wrong-organization credentials are denied |
| Rori Mission Control | No public mode; control plane always requires authentication | All control and administrative operations |
| Telegram Organizer | Access policy can be prepared, but no hosted Organizer gateway is implemented yet | Telegram posts/messages must never be published by this switch |
| Other/external websites | A saved policy alone cannot protect an unrelated server | Connect an enforcing gateway before treating the policy as operational |

This is a website visibility setting, not a grant of tool, trading, deployment or administrative authority. It does not add per-account sharing or SSO between the separate apps. Each private app uses its own HTTP-only browser cookie and validates access through Rori. Fly-Brain remains a locally stored research prototype; its browser-local notes are not synchronized to Rori and must not be treated as private cloud storage.

### Connect a deployed app to its project

Use the opaque project ID from its Rori board (not the readable reference or title):

```dotenv
# All app servers use this backend origin. Use the private API service hostname
# in Compose; use the actual private backend URL in another deployment.
RORI_API_URL=http://api:8080
RADAR_PROJECT_ID=<saved World Future Radar project ID>
FLY_BRAIN_PROJECT_ID=<saved Fly-Brain project ID>
INVESTMENT_PROJECT_ID=<saved Investment Idea Lab project ID>
FLY_BRAIN_PUBLIC_URL=https://flybrain.yourdomain.com
```

For native development, use `http://127.0.0.1:8080` instead of the Compose hostname. Restart a site's server after changing its project ID. Fly-Brain must run with `node web/fly-brain/server.mjs` or its updated Docker image; serving its directory directly with an HTTP file server or the old Nginx image bypasses the login gate. Configure its public HTTPS origin behind a reverse proxy so its authentication cookie is `Secure`. Keep the backend private APIs authenticated in every mode.

Before starting the new backend, run migration **29** with the migration administrator credential through the dedicated migration command. It adds access-policy fields to the existing forced-RLS `projects` table; existing rows default to private. The anonymous lookup is a narrowly scoped database function that returns only one boolean. Unknown, archived, and suspended projects return the same private policy. No customer records or credentials are returned through it.

### API contracts

- `GET /v1/projects/{id}/site-access`: authenticated organization-scoped policy.
- `PUT /v1/projects/{id}/site-access`: administrator-only update with `require_auth`, `version`, and `operation_key`.
- `GET /v1/project-sites/{opaque_id}/policy`: anonymous, rate-limited, noncached visibility boolean; never an account-data endpoint.

No schema is changed during requests. Policy writes and their audit events commit together. Immediately retrying the same operation returns its saved revision without an extra event; an old revision conflicts after a newer change.
