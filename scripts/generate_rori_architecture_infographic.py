#!/usr/bin/env python3
"""Render the source-reviewed Rori architecture poster and its focused views.

Standard library only. Run from any directory; outputs are repository-relative.
See docs/architecture/README.md for evidence, scope and regeneration instructions.
"""

from html import escape
from pathlib import Path
import json


ROOT = Path(__file__).resolve().parents[1]
OUT = ROOT / "docs/assets/architecture"
WIDTH = 2400
REVIEW_DATE = "2026-11-24"
REVISION = "f811e40"

STYLE = """
text { font-family: 'Arial', 'Helvetica Neue', sans-serif; fill: #193735; }
.overline { font-size: 18px; font-weight: 700; letter-spacing: 2.8px; fill: #626e67; }
.hero { font-size: 78px; font-weight: 700; letter-spacing: -2px; }
.dek { font-size: 27px; fill: #53635c; }
.section { font-size: 34px; font-weight: 700; letter-spacing: -.5px; }
.sub { font-size: 22px; fill: #53635c; }
.type { font-size: 16px; font-weight: 700; letter-spacing: 1px; fill: #466e67; }
.name { font-size: 27px; font-weight: 700; }
.body { font-size: 22px; }
.small { font-size: 19px; fill: #53635c; }
.edge-label { font-size: 19px; font-weight: 700; }
.boundary-label { font-size: 18px; font-weight: 700; letter-spacing: 1.2px; }
.line { fill: none; stroke: #56716a; stroke-width: 2.4; }
.async { stroke-dasharray: 9 6; }
.authority { stroke: #b35c36; }
.rule { stroke: #d3d9cf; stroke-width: 1.5; }
"""

COLORS = {
    "internal": ("#edf4ef", "#82a99b"),
    "external": ("#eeefeb", "#a2aaa2"),
    "authority": ("#fcf0e7", "#c48c6b"),
    "data": ("#eaf1f3", "#90a9b4"),
    "target": ("#f6f5ef", "#a9956a"),
    "neutral": ("#ffffff", "#d1d9ce"),
}


def svg_document(content, height, title, description):
    return f'''<svg xmlns="http://www.w3.org/2000/svg" width="{WIDTH}" height="{height}" viewBox="0 0 {WIDTH} {height}" role="img" aria-labelledby="title description">
<title id="title">{escape(title)}</title>
<desc id="description">{escape(description)}</desc>
<defs>
<style>{STYLE}</style>
<marker id="arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="8" markerHeight="8" orient="auto-start-reverse"><path d="M0 1 L9 5 L0 9" fill="none" stroke="#56716a" stroke-width="1.6"/></marker>
<marker id="approval-arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="8" markerHeight="8" orient="auto-start-reverse"><path d="M0 1 L9 5 L0 9" fill="none" stroke="#b35c36" stroke-width="1.6"/></marker>
</defs>
<rect width="{WIDTH}" height="{height}" fill="#f8f8f2"/>
{content}
</svg>
'''


class View:
    def __init__(self, slug, number, title, subtitle, height, evidence):
        self.slug, self.title, self.height = slug, title, height
        self.parts = []
        self.nodes = []
        self.text(64, 48, f"{number:02d}", "overline")
        self.text(125, 50, title, "section")
        self.text(64, 90, subtitle, "sub")
        self.text(64, height - 20, evidence, "small")

    def text(self, x, y, value, cls="body", anchor=None, fill=None):
        attrs = f' text-anchor="{anchor}"' if anchor else ""
        attrs += f' style="fill:{fill}"' if fill else ""
        self.parts.append(f'<text x="{x}" y="{y}" class="{cls}"{attrs}>{escape(value)}</text>')

    def lines(self, x, y, values, cls="body", step=30):
        for i, value in enumerate(values):
            self.text(x, y + step * i, value, cls)

    def node(self, key, x, y, w, h, kind, title, lines, tone="internal"):
        assert all(n[0] != key for n in self.nodes), key
        assert x >= 0 and y >= 0 and x + w <= WIDTH and y + h <= self.height, key
        assert 95 + max(0, len(lines) - 1) * 30 < h, (key, "node text too tall")
        self.nodes.append((key, x, y, w, h))
        fill, stroke = COLORS[tone]
        dash = ' stroke-dasharray="10 7"' if tone == "target" else ""
        self.parts.append(f'<g data-node="{self.slug}-{key}"><rect x="{x}" y="{y}" width="{w}" height="{h}" rx="12" fill="{fill}" stroke="{stroke}" stroke-width="1.8"{dash}/>')
        self.text(x + 24, y + 29, kind.upper(), "type")
        self.text(x + 24, y + 66, title, "name")
        self.lines(x + 24, y + 101, lines)
        self.parts.append("</g>")

    def boundary(self, x, y, w, h, label, target=False):
        self.parts.append(f'<rect x="{x}" y="{y}" width="{w}" height="{h}" rx="18" fill="none" stroke="#9aaa9f" stroke-width="1.8" stroke-dasharray="{10 if target else 3} 7"/>')
        self.text(x + 22, y + 30, label, "boundary-label")

    def arrow(self, points, label, lx, ly, async_=False, authority=False):
        assert label, "Every relationship needs a label"
        path = "M" + " L".join(f"{x},{y}" for x, y in points)
        cls = "line" + (" async" if async_ else "") + (" authority" if authority else "")
        marker = "approval-arrow" if authority else "arrow"
        self.parts.append(f'<path d="{path}" class="{cls}" marker-end="url(#{marker})"/>')
        label_width = len(label) * 10.5 + 20
        self.parts.append(f'<rect x="{lx-label_width/2}" y="{ly-21}" width="{label_width}" height="28" rx="5" fill="#f8f8f2"/>')
        self.text(lx, ly, label, "edge-label", "middle")

    def note(self, x, y, title, lines, tone="internal"):
        color = COLORS[tone][1]
        self.parts.append(f'<line x1="{x}" y1="{y-23}" x2="{x}" y2="{y+12+30*len(lines)}" stroke="{color}" stroke-width="4"/>')
        self.text(x + 20, y, title, "name")
        self.lines(x + 20, y + 37, lines)

    def content(self):
        return "\n".join(self.parts)


def context():
    v = View("01-system-context", 1, "System context · who delegates, decides and executes", "C4 level 1 / Rori is one software system; people, resident clients and outside services have separate authority.", 510, "Evidence: S01–S05, S08–S11, S13 · Technologies and protocols appear in the container view below.")
    v.node("human", 64, 145, 490, 155, "Person", "Owner / operator / viewer", ["Submits objectives; reviews results", "Approves within assigned permissions"], "external")
    v.node("rori", 890, 145, 620, 280, "Software system · self-hosted", "Rori agent control plane", ["Durable, budgeted agent work", "Executive + specialists + independent critic", "Projects, evidence and exact approvals", "Tenant-scoped records and audit history" ])
    v.node("machines", 64, 345, 490, 130, "Software systems · enrolled clients", "Computers + Alien assistants", ["Execute only their granted scope"], "external")
    v.node("models", 1846, 145, 490, 130, "External software systems", "Model providers", ["Generate plans, work and reviews"], "external")
    v.node("systems", 1846, 330, 490, 145, "External software systems", "Identity, tools and delivery", ["WorkOS · MCP · AgentReconcile", "Web / GitHub · notification channels"], "external")
    v.arrow([(554, 220), (890, 220)], "objectives / decisions", 722, 202)
    v.arrow([(554, 400), (890, 400)], "scoped work / receipts", 722, 382)
    v.arrow([(1510, 215), (1846, 215)], "bounded model calls", 1678, 197)
    v.arrow([(1510, 400), (1846, 400)], "governed integrations", 1678, 382)
    return v


def containers():
    v = View("02-runtime-containers", 2, "Runtime containers · the durable control plane", "C4 level 2 / Applications and data stores. Boxes inside a process are described in views 3–5, rather than drawn as services.", 1130, "Evidence: S01–S08 · Core relationships shown; device/tool paths are expanded in view 4. No line implies exactly-once effects.")
    v.node("browser", 64, 140, 440, 145, "Client · web / phone", "Browser", ["Console + /mobile workspace", "HTTP-only session cookie"], "external")
    v.node("cli", 650, 140, 440, 145, "Client · Go / HTTP", "CLI + service clients", ["cmd/rori · automation", "Organization-scoped bearer token"], "external")
    v.node("workos", 1236, 140, 440, 145, "External system · configured", "WorkOS", ["AuthKit sign-in; JWT verification", "Signed identity webhooks"], "external")
    v.node("providers", 1822, 140, 514, 145, "External systems · HTTPS", "LLM providers", ["OpenAI · Anthropic · Gemini", "Perplexity + compatible gateways"], "external")
    v.boundary(40, 365, 2320, 590, "RORI SYSTEM BOUNDARY · API AND WORKER ARE SEPARATE GO PROCESSES")
    v.node("console", 64, 425, 440, 175, "Container · Next.js 16 / React 19", "Console", ["Operator interface; server API proxy", "Token stays in server-side requests", "No model-provider keys in browser"])
    v.node("api", 650, 425, 440, 175, "Container · Go 1.25", "API · rorid api", ["Auth, roles, validation, repositories", "Outbox dispatcher + maintenance", "Execution queues and notifications"])
    v.node("temporal", 1236, 425, 440, 175, "Container · Temporal server", "Workflow service", ["Durable history and task queues", "Retries, waits and cancellation", "Stores V3 and V1/V2 histories"], "data")
    v.node("worker", 1822, 425, 514, 175, "Container · Go / Temporal SDK", "Worker · rorid worker", ["Runs workflows and I/O activities", "Polls Temporal workflow / activity tasks", "Model Steward + device workflows"])
    v.node("application-db", 650, 750, 440, 175, "Data store · PostgreSQL 16", "Application database", ["Run state, checkpoints and outboxes", "Journal, encrypted keys and events", "Tenant-private rows use forced RLS"], "data")
    v.node("temporal-db", 1236, 750, 440, 175, "Data stores · PostgreSQL 16", "Temporal databases", ["Execution history / visibility", "Separate databases in Compose", "Same local PostgreSQL server"], "data")
    v.node("redis", 1822, 750, 514, 175, "Data store · Redis 7", "Coordination", ["Request limits; provider leases", "Circuit state; not application truth"], "data")
    v.arrow([(284, 285), (284, 425)], "HTTPS", 284, 350)
    v.arrow([(870, 285), (870, 425)], "HTTPS · bearer", 870, 350)
    v.arrow([(1000, 425), (1000, 327), (1456, 327), (1456, 285)], "HTTPS · verify / JWKS", 1270, 327)
    v.arrow([(2079, 425), (2079, 285)], "HTTPS · egress guard", 2079, 350)
    v.arrow([(504, 515), (650, 515)], "HTTP JSON", 577, 497)
    v.arrow([(1090, 515), (1236, 515)], "gRPC start", 1163, 497, async_=True)
    v.arrow([(1822, 515), (1676, 515)], "gRPC poll", 1749, 497, async_=True)
    v.arrow([(870, 600), (870, 750)], "SQL · atomic writes", 870, 705)
    v.arrow([(1456, 600), (1456, 750)], "SQL · history", 1456, 705)
    v.arrow([(1940, 600), (1940, 660), (1050, 660), (1050, 750)], "SQL · fenced steps", 1695, 645)
    v.arrow([(1090, 550), (1130, 550), (1130, 735), (1848, 735), (1848, 750)], "Redis protocol · API request limits", 1380, 735)
    v.arrow([(2200, 600), (2200, 750)], "Redis · leases", 2200, 705)
    v.note(64, 1008, "Process-level responsibilities", ["Dispatcher, maintenance and admission run inside the API; they are not separate deployed microservices."])
    return v


def execution():
    v = View("03-durable-execution", 3, "Dynamic view · one objective becomes reviewed work", "V3 is the default for resumable specialists. Workflow code orchestrates deterministically; activities perform I/O.", 710, "Evidence: S03–S06 · These are logical steps inside API/worker processes. Defaults are frozen per run and can be configured.")
    xs = [64, 645, 1226, 1807]
    v.node("submit", xs[0], 140, 490, 175, "1 · API transaction", "Accept a durable run", ["Validate Idempotency-Key and scope", "Freeze tools, roles, routes and budgets", "Commit run + event + start outbox"])
    v.node("dispatch", xs[1], 140, 490, 175, "2 · API → Temporal", "Dispatch / resume", ["Retry delivery with stable workflow ID", "PrepareRunV2 → ManagerV3", "Workflow waits survive restarts"])
    v.node("delegate", xs[2], 140, 490, 175, "3 · Worker activities", "Executive delegates", ["Research and engineering in parallel", "Independent critic follows each job", "Reviews return to executive context"])
    v.node("finish", xs[3], 140, 490, 175, "4 · Worker → PostgreSQL", "Synthesize and finalize", ["Commit final state and answer", "Save results, evidence and events", "Client polls run / ordered events"])
    for i, label in enumerate(["outbox delivery", "activity tasks", "reviewed results"]):
        v.arrow([(xs[i] + 490, 235), (xs[i+1], 235)], label, xs[i] + 535, 350, async_=i < 2)
    v.boundary(40, 397, 1660, 245, "SPECIALIST TURN LOOP · POSTGRESQL CHECKPOINTS")
    v.node("turn", 64, 455, 450, 150, "Worker · SpecialistTurn", "Rebuild and generate", ["Assignment + checkpoint + later turns", "Budget admission before provider call"])
    v.node("tool", 645, 455, 450, 150, "Worker · SpecialistTool", "Run / await one tool", ["Save output by deterministic call step", "Approval or device wait heartbeats"])
    v.node("report", 1226, 455, 450, 150, "Worker · structured contract", "submit_report", ["Ends job; persist observed evidence", "Failed job can continue via resume_job"])
    v.arrow([(514, 530), (645, 530)], "tool calls", 580, 512)
    v.arrow([(1095, 530), (1226, 530)], "report ready", 1160, 512)
    v.arrow([(870, 605), (870, 625), (280, 625), (280, 605)], "saved tool results → next turn", 560, 625, async_=True)
    v.note(1770, 440, "Recovery contract", ["Retry activities; reuse saved steps.", "Park on provider / budget exhaustion.", "Unknown external effects need review.", "No universal exactly-once guarantee."], "authority")
    return v


def authority():
    v = View("04-authority-and-tools", 4, "Trust and authority · a model request is never permission", "Human approval binds an immutable request hash. Device commands always require approval; a pinned MCP tool can have an admin-set auto policy.", 735, "Evidence: S05–S11 · OS process rights remain those of the resident-agent user; a workspace boundary is not a VM/container sandbox.")
    v.node("identity", 64, 140, 490, 150, "API boundary", "Resolve principal and tenant", ["JWT / PAT / service / guest / device", "Role + scopes + active membership"], "authority")
    v.node("policy", 645, 140, 490, 150, "Runtime boundary", "Apply frozen grants and limits", ["Tool enabled? Role and capability?", "Budget, egress, quarantine, policy"], "authority")
    v.node("approval", 1226, 140, 490, 150, "Human authority boundary", "Propose → approve / deny", ["Exact payload + SHA-256 hash", "Models cannot self-approve"], "authority")
    v.node("journal", 1807, 140, 490, 150, "Database / dispatch boundary", "Execute the saved request", ["Journal before external dispatch", "Recheck pinned MCP contract"], "authority")
    for i, label in enumerate(["authenticated scope", "approval if required", "approved / auto policy"]):
        xs = [64, 645, 1226, 1807]
        v.arrow([(xs[i] + 490, 220), (xs[i+1], 220)], label, xs[i] + 535, 325, authority=True)
    v.node("read", 64, 395, 690, 175, "Read path · bounded I/O", "Web / GitHub / record reads", ["Web and GitHub use guarded GET requests", "Untrusted results pass the memory firewall", "Device reads run with granted capabilities"])
    v.node("computer", 855, 395, 690, 175, "Device boundary · cmd/rori-device", "Resident computer agent", ["Outbound signed HTTPS; local Ed25519 identity", "Workspace confinement + executable allowlist", "command.run approval → job → signed receipt"])
    v.node("external", 1646, 395, 690, 175, "Third-party boundary · optional connectors", "MCP + AgentReconcile", ["Pinned MCP calls; tickets and Stripe refunds", "completed = response; verified = observed effect", "unknown = do not repeat automatically"], "external")
    v.note(64, 625, "Credential boundary", ["API + worker use server-side vault operations; AES-GCM locally / Cloud KMS in production."])
    v.note(1330, 625, "Audit boundary", ["Append-only application events; device receipts have separate signatures."], "authority")
    return v


def data():
    v = View("05-data-and-components", 5, "Data and component view · ownership, lineage and controls", "The API and activities call typed repositories. Private records are tenant-scoped; shared identity and reference data have explicit exceptions.", 645, "Evidence: S03, S06–S08, S12–S14 · Relationships are conceptual; the evidence notebook lists schema and source locations.")
    v.node("project", 64, 145, 390, 145, "Application record · PostgreSQL", "Project / objective", ["Owns bounded work and inputs", "Versioned Alien project context"], "data")
    v.node("run", 645, 145, 390, 145, "Application record · PostgreSQL", "Session / run", ["Frozen config and conversation", "Checkpoints; model attempts"], "data")
    v.node("job", 1226, 145, 390, 145, "Application record · PostgreSQL", "Job / result / evidence", ["Delegation, review, continuation", "Observed vs model-authored"], "data")
    v.node("decision", 1807, 145, 490, 145, "Application record · PostgreSQL", "Decision / approval / action", ["Human adoption or exact authority", "Immutable accepted / settled content"], "data")
    for start, end, label, lx in [(454, 645, "scopes work", 550), (1035, 1226, "produces jobs", 1130), (1616, 1807, "supports proposals", 1712)]:
        v.arrow([(start, 220), (end, 220)], label, lx, 329)
    v.note(64, 405, "Application truth · PostgreSQL", ["Organizations, projects, runs, jobs and evidence", "Outboxes, approvals and external-action journal", "Encrypted credentials; append-only audit events"], "data")
    v.note(855, 405, "Execution truth · Temporal", ["Schedules what remains pending or retryable", "History and visibility are separate databases", "Workflow replay is not model-output replay"], "data")
    v.note(1646, 405, "Runtime controls · Go packages", ["Model Steward → routes and outcome learning", "Sentinel → findings, incidents, quarantine", "Maintenance → scans, hooks, notifications"])
    v.text(64, 592, "Redis coordinates admission; JSON logs diagnose behavior. Neither replaces durable application records.", "sub")
    return v


def collaborators():
    v = View("06-collaborators-and-applications", 6, "Collaborators and product boundary · shared control, scoped work", "Alien assistants and satellite applications reuse Rori's authorization and durable records; they do not become central agent roles.", 660, "Evidence: S12–S14 · Product applications have their own code and release paths. Their presence in the repository does not prove deployment.")
    v.node("assistant", 64, 145, 490, 175, "External client · scoped guest token", "Codex / Claude / Gemini CLI", ["Claims an assigned project task", "Heartbeats and checkpoints progress", "Submits a reviewed handoff"], "external")
    v.node("protocol", 645, 145, 490, 175, "Component · Go API / repositories", "Alien runtime protocol", ["Task / account / workspace leases", "Versioned context and successor handover", "Guest cannot approve or read vault keys"])
    v.node("owner", 1226, 145, 490, 175, "Person + application records", "Human review and acceptance", ["Inspect entries, artifacts and evidence", "Accept or request a revision", "Saved authority remains with the owner"], "authority")
    v.node("project", 1807, 145, 490, 175, "Application record · PostgreSQL", "Project context and tasks", ["Durable assignments and checkpoints", "Scoped histories and handoffs", "Shared-project cards are read-only"], "data")
    for start, end, label, lx in [(554, 645, "HTTPS protocol", 600), (1135, 1226, "review handoff", 1180), (1716, 1807, "adopt result", 1760)]:
        v.arrow([(start, 230), (end, 230)], label, lx, 355)
    v.note(64, 435, "Research and analysis applications", ["World Future Radar · Fly-Brain NeuroAI", "Investment Lab · Citizen Scientist Lab", "Project-specific models and records via Go APIs"])
    v.note(855, 435, "Delivery and operations applications", ["Agent Plugin Studio · Mobile App Studio", "IncomeManager · Telegram Inbox · CyberGuard", "Separate UIs; shared tenant / project controls"])
    v.note(1646, 435, "Background and integration components", ["Notifications: email / Telegram / hooks / API", "Project scans and scheduled work admission", "CyberGuard observations and containment records"])
    return v


def deployment():
    v = View("07-deployment", 7, "Deployment view · local topology and the defined cloud target", "Deployment configuration is evidence of a design. This scan does not establish which services are running or certify cloud recovery.", 700, "Evidence: S01, S13–S15 · Nine steady services + three initialization jobs in root Compose; optional apps have separate deployment paths.")
    v.boundary(40, 130, 1125, 465, "CURRENT COMPOSE DEFINITION · ONE HOST")
    v.node("local-apps", 64, 190, 490, 175, "Containers · loopback bindings", "Console + project apps", ["Console :3000 · Radar :3100", "Fly-Brain :3200 · CyberGuard :3900", "HTTPS edge is configured separately"])
    v.node("local-control", 625, 190, 490, 175, "Containers · private network", "API + worker", ["API 127.0.0.1:8080", "Worker polls Temporal task queue", "API hosts dispatcher and maintenance"])
    v.node("local-state", 64, 445, 1051, 125, "Containers · private storage", "PostgreSQL · Redis · Temporal", ["No PostgreSQL / Redis host ports; Temporal 127.0.0.1:7233. Persistent named volumes."], "data")
    v.arrow([(554, 270), (625, 270)], "HTTP", 590, 407)
    v.arrow([(870, 365), (870, 445)], "SQL / Redis / gRPC", 870, 410)
    v.boundary(1235, 130, 1125, 465, "TERRAFORM TARGET · PROVISIONING / STAGING EVIDENCE REQUIRED", target=True)
    v.node("cloud-compute", 1260, 190, 490, 175, "Target · GCP managed compute", "HTTPS load balancer → Cloud Run", ["Cloud Armor; API + web applications", "Continuous Cloud Run worker pool", "Regional standby services"], "target")
    v.node("cloud-state", 1820, 190, 490, 175, "Target · managed state", "Cloud SQL HA + Memorystore", ["PITR + cross-region SQL replica", "KMS / Secret Manager / runtime IAM", "Configured external Temporal endpoint"], "target")
    v.arrow([(1750, 270), (1820, 270)], "private I/O", 1785, 407)
    v.note(1260, 475, "Validate before production claims", ["Identity and tenant isolation · crash / restore drills · failover", "Load / soak checks · observability · independent security evidence"], "target")
    v.text(64, 652, "Other apps: Investment Lab · Plugin Studio · IncomeManager · Scientist Lab · Mobile Studio · Telegram Inbox.", "sub")
    return v


def review():
    v = View("08-architecture-review", 8, "Architecture review · preserve the boundaries, close the evidence gaps", "Recommendations from source inspection, separate from implemented controls and the infrastructure target.", 455, "Reviewed 24 Nov 2026 · Repository f811e40 · C4 notation + transactional outbox references are linked in docs/architecture/README.md.")
    v.note(64, 160, "Preserve", ["Separate API, orchestration and effect execution.", "Commit application state and outbox together.", "Keep policy, scope and budgets frozen per run.", "Treat untrusted tool results as data." ])
    v.note(855, 160, "Make guarantees explicit", ["Retries can occur; persist and reuse results.", "Distinguish response from verified effect.", "Unknown effects require operator investigation.", "Audit append-only ≠ signed tamper-proof chain."], "authority")
    v.note(1646, 160, "Next engineering priorities", ["Measure queue, outbox and approval-wait age.", "Exercise restore and regional failover.", "Audit API / worker decrypt privileges by purpose.", "Refresh older diagrams and truth registries."], "target")
    v.text(64, 382, "Scope: architecture and configuration scan; no secrets read, services changed, deployments performed, or runtime certification asserted.", "sub")
    return v


def main():
    OUT.mkdir(parents=True, exist_ok=True)
    views = [context(), containers(), execution(), authority(), data(), collaborators(), deployment(), review()]
    poster = [f'<rect x="0" y="0" width="{WIDTH}" height="252" fill="#eaf0e7"/>']
    header = View("header", 0, "", "", 252, "")
    header.parts.clear()
    header.text(64, 48, "RORI  /  ARCHITECTURE ATLAS", "overline")
    header.text(64, 137, "Durable agents. Explicit human authority.", "hero")
    header.text(64, 194, "Source-reviewed system map  ·  24 November 2026  ·  context, containers, behavior, trust, data and deployment", "dek")
    poster.append(header.content())
    y = 285
    for view in views:
        standalone = svg_document(view.content(), view.height, f"Rori — {view.title}", "Source-reviewed architecture. " + view.title)
        (OUT / f"{view.slug}.svg").write_text(standalone, encoding="utf-8")
        poster.append(f'<g transform="translate(0 {y})">{view.content()}</g>')
        y += view.height + 42
        poster.append(f'<line x1="64" y1="{y-23}" x2="2336" y2="{y-23}" class="rule"/>')
    footer = View("footer", 0, "", "", 110, "")
    footer.parts.clear()
    footer.text(64, 30, "KEY", "overline")
    footer.text(155, 30, "Green: implemented core     Grey: external system     Blue: durable store     Copper: authority     Dashed box: defined target", "small")
    footer.text(64, 72, "Arrow = direction of request / data relationship. Dashed arrow = durable dispatch / polling. Dotted outline = system or deployment boundary.", "small")
    footer.text(2336, 105, f"RORI · {REVIEW_DATE} · {REVISION}", "overline", "end")
    poster.append(f'<g transform="translate(0 {y})">{footer.content()}</g>')
    height = y + 145
    path = OUT / "rori-architecture-infographic.svg"
    path.write_text(svg_document("\n".join(poster), height, "Rori architecture atlas", "Eight architecture views of the source-reviewed Rori control plane, with explicit trust boundaries, durable execution, external effect semantics, data ownership, collaborators, product applications, local deployment and unprovisioned cloud target."), encoding="utf-8")
    manifest = {"title": "Rori architecture atlas", "review_date": REVIEW_DATE, "source_revision": REVISION, "width": WIDTH, "height": height, "poster": path.name, "views": [{"file": f"{v.slug}.svg", "title": v.title, "width": WIDTH, "height": v.height} for v in views]}
    (OUT / "manifest.json").write_text(json.dumps(manifest, indent=2) + "\n", encoding="utf-8")
    print(f"Generated {path.relative_to(ROOT)} ({WIDTH} × {height}) and {len(views)} focused views")


if __name__ == "__main__":
    main()
