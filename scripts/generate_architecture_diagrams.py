#!/usr/bin/env python3
"""Generate the maintained Rori architecture SVG assets."""

from html import escape
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
OUT = ROOT / "web" / "public" / "architecture"


def diagram(width: int, height: int, title: str, subtitle: str):
    parts = [f'''<svg xmlns="http://www.w3.org/2000/svg" width="{width}" height="{height}" viewBox="0 0 {width} {height}" role="img" aria-labelledby="title desc">
<title id="title">{escape(title)}</title><desc id="desc">{escape(subtitle)}</desc>
<defs>
  <filter id="shadow" x="-10%" y="-10%" width="120%" height="130%"><feDropShadow dx="0" dy="5" stdDeviation="7" flood-color="#18273a" flood-opacity=".09"/></filter>
  <marker id="arrow" markerWidth="13" markerHeight="13" refX="11" refY="6.5" orient="auto"><path d="M0 0L13 6.5L0 13Z" fill="#64748b"/></marker>
  <marker id="greenArrow" markerWidth="13" markerHeight="13" refX="11" refY="6.5" orient="auto"><path d="M0 0L13 6.5L0 13Z" fill="#5f7c68"/></marker>
  <marker id="copperArrow" markerWidth="13" markerHeight="13" refX="11" refY="6.5" orient="auto"><path d="M0 0L13 6.5L0 13Z" fill="#a87955"/></marker>
  <style>
    text{{font-family:"IBM Plex Sans",Inter,-apple-system,BlinkMacSystemFont,"Segoe UI",sans-serif}}
    .canvas{{fill:#f5f1e8}}.header{{fill:#132133}}.title{{font-size:42px;font-weight:750;letter-spacing:-.7px;fill:#fff}}
    .subtitle{{font-size:18px;fill:#c9d3dd}}.eyebrow{{font-size:13px;font-weight:750;letter-spacing:2px;fill:#a87955}}
    .section{{font-size:15px;font-weight:750;letter-spacing:1.7px;fill:#59695b}}.section-note{{font-size:14px;fill:#756f66}}
    .kicker{{font-size:12px;font-weight:750;letter-spacing:1.25px}}.heading{{font-size:22px;font-weight:720;letter-spacing:-.2px;fill:#272822}}
    .body{{font-size:15px;fill:#4e4b44}}.small{{font-size:13px;fill:#6f6961}}.tiny{{font-size:12px;fill:#777168}}
    .card{{stroke-width:1.8;filter:url(#shadow)}}.neutral{{fill:#fcfaf5;stroke:#d7cfc0}}.operational{{fill:#eef3ea;stroke:#7c8974}}
    .platform{{fill:#edf2f4;stroke:#74848c}}.authority{{fill:#f3e7dc;stroke:#a87955}}.external{{fill:#f7efe5;stroke:#b58a55}}
    .planned{{fill:#faf7f0;stroke:#a87955;stroke-dasharray:9 7}}.danger{{fill:#f2dfdb;stroke:#b85f4b}}
    .boundary{{fill:#faf8f2;stroke:#c9c0b2;stroke-width:2}}.lane{{fill:#f2ede4;stroke:#ddd5c9;stroke-width:1.5}}
    .flow{{fill:none;stroke:#64748b;stroke-width:3;marker-end:url(#arrow)}}.flow-green{{fill:none;stroke:#5f7c68;stroke-width:3.5;marker-end:url(#greenArrow)}}
    .flow-copper{{fill:none;stroke:#a87955;stroke-width:3.3;marker-end:url(#copperArrow)}}.flow-dashed{{fill:none;stroke:#a87955;stroke-width:2.7;stroke-dasharray:9 8;marker-end:url(#copperArrow)}}
    .label{{font-size:12px;font-weight:650;fill:#5f6770}}.status{{font-size:11px;font-weight:760;letter-spacing:.8px}}
  </style>
</defs>
<rect class="canvas" width="{width}" height="{height}"/><rect class="header" width="{width}" height="170"/>
<text class="eyebrow" x="72" y="48">AUTONOMOUS AGENT CONTROL PLATFORM</text><text class="title" x="72" y="98">{escape(title)}</text>
<text class="subtitle" x="74" y="137">{escape(subtitle)}</text>
<rect x="{width-560}" y="54" width="488" height="50" rx="25" fill="#203247" stroke="#526579"/><circle cx="{width-525}" cy="79" r="7" fill="#7c8974"/>
<text x="{width-505}" y="85" font-size="13" font-weight="700" letter-spacing="1.1" fill="#e7edf2">AUTHORITY IS EXPLICIT · EVENTS ARE DURABLE</text>
''']
    return parts


def rect(parts, x, y, w, h, css="boundary", r=20):
    parts.append(f'<rect class="{css}" x="{x}" y="{y}" width="{w}" height="{h}" rx="{r}"/>')


def text(parts, x, y, value, css="body", anchor=None):
    anchor_attr = f' text-anchor="{anchor}"' if anchor else ""
    parts.append(f'<text class="{css}" x="{x}" y="{y}"{anchor_attr}>{escape(value)}</text>')


COLORS = {
    "operational": "#59695b", "platform": "#5e7480", "authority": "#9d6d49",
    "external": "#9b744d", "planned": "#9d6d49", "danger": "#9b4c40", "neutral": "#6f6961",
}


def card(parts, x, y, w, h, kicker, title_value, lines, kind="neutral", status=None):
    parts.append(f'<rect class="card {kind}" x="{x}" y="{y}" width="{w}" height="{h}" rx="16"/>')
    color = COLORS[kind]
    parts.append(f'<text class="kicker" x="{x+24}" y="{y+31}" fill="{color}">{escape(kicker.upper())}</text>')
    if status:
        sw = max(94, len(status) * 8 + 26)
        parts.append(f'<rect x="{x+w-sw-18}" y="{y+14}" width="{sw}" height="26" rx="13" fill="{color}" opacity=".12"/>')
        parts.append(f'<text class="status" x="{x+w-30}" y="{y+32}" text-anchor="end" fill="{color}">{escape(status.upper())}</text>')
    parts.append(f'<text class="heading" x="{x+24}" y="{y+70}">{escape(title_value)}</text>')
    for index, line in enumerate(lines):
        parts.append(f'<text class="body" x="{x+24}" y="{y+104+index*27}">{escape(line)}</text>')


def flow(parts, path, kind="flow", label=None, lx=0, ly=0):
    parts.append(f'<path class="{kind}" d="{path}"/>')
    if label:
        width = len(label) * 7.2 + 26
        parts.append(f'<rect x="{lx-width/2:.1f}" y="{ly-18}" width="{width:.1f}" height="25" rx="12" fill="#f5f1e8"/>')
        parts.append(f'<text class="label" x="{lx}" y="{ly}" text-anchor="middle">{escape(label)}</text>')


def save(parts, filename):
    parts.append("</svg>\n")
    OUT.mkdir(parents=True, exist_ok=True)
    (OUT / filename).write_text("".join(parts), encoding="utf-8")


def full_architecture():
    p = diagram(3200, 2200, "Rori / Complete Architecture", "Identity, authority, durable orchestration, model routing, computer agents, evidence and operations in one system map")

    # Entry plane.
    text(p, 70, 215, "01 / ACTORS AND TRUSTED ENTRY", "section")
    card(p, 70, 240, 420, 180, "Human authority", "Owners and operators", ["WorkOS session or personal token", "Admin · operator · viewer membership", "Only humans adopt durable decisions"], "neutral", "AUTHENTICATED")
    card(p, 70, 450, 420, 180, "Client channels", "Mission Control and CLI", ["Next.js console · Go terminal client", "Projects · missions · approvals · audit", "Server-side API proxy; no browser secrets"], "platform", "OPERATIONAL")
    card(p, 70, 660, 420, 210, "Remote execution", "Computer agents", ["Windows Service · macOS launchd", "Linux systemd · outbound HTTPS", "Ed25519 identity · local capability gate"], "operational", "OPERATIONAL")
    card(p, 70, 900, 420, 190, "Automation", "Service clients", ["Organization-scoped service tokens", "Expiring scopes · hash-only storage", "Immediate revocation and audit events"], "neutral", "OPERATIONAL")

    # System boundary and lanes.
    rect(p, 550, 220, 2050, 1690, "boundary", 26)
    rect(p, 580, 244, 550, 34, "lane", 17)
    text(p, 605, 267, "Rori CONTROL PLANE · ORGANIZATION BOUNDARY", "section")

    text(p, 595, 330, "02 / EDGE AND EXPERIENCE", "section")
    card(p, 595, 355, 350, 190, "Public entry", "HTTPS edge", ["Stable control domain · TLS", "Caddy on VPS / load balancer at scale", "Only application routes are public"], "platform", "EDGE")
    card(p, 985, 355, 560, 190, "Product applications", "Next.js experience plane", ["Mission Control · World Future Radar", "Fly-Brain NeuroAI · documentation", "HTTP-only session and typed server adapters"], "operational", "OPERATIONAL")
    card(p, 1585, 355, 450, 190, "Control API", "Go HTTP service", ["Strict request decoding and validation", "Role, permission and organization scope", "Transactional domain repositories"], "operational", "OPERATIONAL")
    card(p, 2075, 355, 480, 190, "Identity", "Principal resolution", ["WorkOS JWT · PAT · service token", "Device signature · enrollment grant", "Caller cannot select arbitrary tenant"], "authority", "ENFORCED")
    flow(p, "M490 540H545V450H595", "flow-green", "browser · CLI", 545, 433)
    flow(p, "M945 450H985", "flow-green")
    flow(p, "M1545 450H1585", "flow-green")
    flow(p, "M2035 450H2075", "flow-copper")

    text(p, 595, 620, "03 / AUTHORITY AND GOVERNANCE", "section")
    card(p, 595, 645, 360, 210, "Identity context", "Tenant boundary", ["Active organization membership", "Forced PostgreSQL row-level security", "Cross-tenant lookup returns 404"], "authority", "ENFORCED")
    card(p, 995, 645, 360, 210, "Distributed guard", "Rate and capacity limits", ["Principal and organization buckets", "Concurrent workflow/provider limits", "Redis leases and circuit breakers"], "authority", "ENFORCED")
    card(p, 1395, 645, 360, 210, "Action authority", "Capabilities and policy", ["Device grants · workspace confinement", "Executable allowlist · bounded tools", "Generic policy engine remains staged"], "authority", "MIXED")
    card(p, 1795, 645, 360, 210, "Human decision", "Exact-action approval", ["Immutable proposal and payload hash", "Approve or deny as explicit operation", "Models may propose; never self-approve"], "authority", "ENFORCED")
    card(p, 2195, 645, 360, 210, "Knowledge authority", "Decision lifecycle", ["Proposed · accepted · rejected", "Supersession creates a linked proposal", "Accepted content is immutable"], "operational", "OPERATIONAL")
    flow(p, "M955 750H995", "flow-copper")
    flow(p, "M1355 750H1395", "flow-copper")
    flow(p, "M1755 750H1795", "flow-copper")
    flow(p, "M2155 750H2195", "flow-copper")

    text(p, 595, 930, "04 / DURABLE EXECUTION", "section")
    card(p, 595, 955, 360, 235, "Submission", "Atomic run intake", ["Session · message · frozen context", "Run · event · Temporal outbox", "Idempotency scoped to organization", "One active run per session"], "operational", "TRANSACTIONAL")
    card(p, 995, 955, 360, 235, "Reliable dispatch", "Outbox and reconciler", ["Stable workflow and operation IDs", "Duplicate delivery is idempotent", "Cancellation uses the same bridge", "Repairs terminal state after recovery"], "operational", "OPERATIONAL")
    card(p, 1395, 955, 360, 235, "Workflow history", "Temporal", ["JarvisRun V1 compatibility", "Organization-aware JarvisRun V2", "Retry timers · cancellation · replay", "No large transcripts in history"], "external", "DURABLE")
    card(p, 1795, 955, 360, 235, "Execution", "Go worker pool", ["Executive generation activities", "Specialist and critic activities", "Saved-step reuse and finalization", "Provider leases before model calls"], "operational", "OPERATIONAL")
    card(p, 2195, 955, 360, 235, "Agent runtime", "Manager and specialists", ["Executive · research · engineering", "Automatic critic review", "8 executive rounds · 12 jobs", "16 executive tool-call budget"], "operational", "BOUNDED")
    flow(p, "M955 1070H995", "flow-green")
    flow(p, "M1355 1070H1395", "flow-green")
    flow(p, "M1755 1070H1795", "flow-green")
    flow(p, "M2155 1070H2195", "flow-green")

    text(p, 595, 1265, "05 / DATA, MEMORY AND EVIDENCE", "section")
    card(p, 595, 1290, 460, 235, "Application truth", "PostgreSQL", ["Organizations · users · projects", "Work · sessions · runs · jobs", "Results · evidence · artifacts", "Events · outboxes · approvals"], "operational", "SOURCE OF TRUTH")
    card(p, 1095, 1290, 360, 235, "Workflow truth", "Temporal databases", ["Event-sourced workflow histories", "Visibility and durable timers", "Separate application and Temporal DBs", "Versioned workflow compatibility"], "external", "PRIVATE")
    card(p, 1495, 1290, 360, 235, "Coordination state", "Redis", ["Atomic distributed rate limits", "Provider concurrency leases", "Circuit-breaker state", "Conservative read fallback"], "platform", "OPERATIONAL")
    card(p, 1895, 1290, 310, 235, "Secret boundary", "Vault and KMS", ["Encrypted provider credentials", "API returns metadata only", "Worker decrypts at execution", "DPAPI on Windows devices"], "authority", "RESTRICTED")
    card(p, 2245, 1290, 310, 235, "Knowledge", "Evidence records", ["Supplied vs model knowledge", "Stable result/evidence IDs", "Project-scoped decisions", "Vector retrieval planned"], "operational", "MIXED")
    flow(p, "M775 1190V1290", "flow-green")
    flow(p, "M1175 1190V1240H1275V1290", "flow")
    flow(p, "M1975 1190V1240H1675V1290", "flow")
    flow(p, "M2375 1190V1290", "flow-green")

    text(p, 595, 1600, "06 / AUDIT, OPERATIONS AND RECOVERY", "section")
    card(p, 595, 1625, 445, 225, "Reconstruction", "Audit and replay", ["Append-only organization events", "Run ordering and affected records", "Signed computer-agent receipts", "Traces derived from durable records"], "operational", "OPERATIONAL")
    card(p, 1080, 1625, 445, 225, "Operations", "Health and telemetry", ["Structured JSONL correlation IDs", "Provider latency and token usage", "Workflow backlog and circuit state", "OpenTelemetry export remains staged"], "platform", "MIXED")
    card(p, 1565, 1625, 445, 225, "Recovery", "Backup and reconciliation", ["PostgreSQL backup and restore", "Temporal state reconciliation", "Encrypted off-site copies", "RPO/RTO certification pending"], "planned", "GATE")
    card(p, 2050, 1625, 505, 225, "Delivery security", "Build and supply chain", ["Tests · race checks · replay checks", "SBOM · image scans · signed images", "Two-tenant isolation audit", "Pen test and 24h soak remain release gates"], "planned", "BETA GATE")

    # External services.
    text(p, 2660, 215, "07 / EXTERNAL SYSTEMS", "section")
    card(p, 2660, 240, 470, 190, "Identity service", "WorkOS AuthKit", ["Hosted sign-in · MFA · organizations", "SAML/OIDC portal · Directory Sync", "Signed webhooks and cached JWKS"], "external", "INTEGRATED")
    card(p, 2660, 475, 470, 230, "Provider boundary", "Model providers", ["OpenAI: executive tool-capable path", "Anthropic: specialist and critic", "Gemini: research and specialist", "OpenRouter/local adapters configurable"], "external", "ROUTED")
    card(p, 2660, 750, 470, 235, "Resident runtime", "Connected computers", ["One-time enrollment · fingerprint verify", "Signed pull, heartbeat, lease and receipt", "Workspace read/list · system information", "command.run always requires approval"], "operational", "SIGNED HTTPS")
    card(p, 2660, 1030, 470, 210, "Project products", "Independent web applications", ["World Future Radar :3100", "Fly-Brain NeuroAI :3200", "Health, version and project status", "Linked from Mission Control portfolio"], "operational", "OPERATIONAL")
    card(p, 2660, 1285, 470, 220, "Future capability", "Tool and retrieval gateway", ["Web · GitHub · scoped files", "Sandboxed execution · MCP validation", "Document ingestion · pgvector", "Every effect receives policy + receipt"], "planned", "PLANNED")
    card(p, 2660, 1550, 470, 300, "Deployment choices", "Portable container platform", ["Today: local Docker Compose", "Low-cost: OVH VPS + Caddy", "Scale: split compute and managed data", "Defined target: GCP Cloud Run/SQL", "Stable domain keeps devices enrolled", "All databases remain private"], "platform", "PORTABLE")

    # External flows.
    flow(p, "M2660 335H2585V400H2555", "flow-dashed", "session and org claims", 2620, 385)
    flow(p, "M2555 1070H2625V590H2660", "flow-copper", "bounded provider request", 2610, 735)
    flow(p, "M490 765H530V805H595V750", "flow-copper", "signed device protocol", 545, 795)
    flow(p, "M2660 865H2580V520H2555", "flow-copper")

    # Footer legend.
    rect(p, 70, 1965, 3060, 170, "lane", 20)
    text(p, 105, 2005, "READING THE MAP", "section")
    legend = [("#eef3ea", "#7c8974", "Operational behavior"), ("#edf2f4", "#74848c", "Platform or deployment layer"), ("#f3e7dc", "#a87955", "Authority boundary"), ("#f7efe5", "#b58a55", "External dependency"), ("#faf7f0", "#a87955", "Planned or unverified gate")]
    x = 105
    for fill, stroke, label in legend:
        p.append(f'<rect x="{x}" y="2030" width="24" height="24" rx="6" fill="{fill}" stroke="{stroke}" stroke-width="2"/>')
        text(p, x + 36, 2048, label, "small")
        x += 340
    text(p, 105, 2095, "Core invariant: an agent may reason freely, but it cannot exercise authority it was never granted.", "body")
    text(p, 3095, 2095, "Rori · COMPLETE ARCHITECTURE · 2026-09", "tiny", "end")
    save(p, "jarvis-full-architecture.svg")


def scaling_architecture():
    p = diagram(3000, 1500, "Rori / Scalable Deployment Path", "A low-cost start with explicit boundaries for vertical growth, service separation and high availability")
    text(p, 70, 215, "ONE PERMANENT CONTROL DOMAIN", "section")
    rect(p, 70, 235, 2860, 110, "lane", 18)
    text(p, 110, 282, "control.yourdomain.com", "heading")
    text(p, 110, 316, "Computer agents and users retain one endpoint while DNS and routing move between deployment stages.", "body")
    flow(p, "M470 290H2820", "flow-green", "TLS · authenticated browser traffic · signed device HTTPS", 1700, 280)

    stages = [
        (70, "PHASE 1 · PRIVATE MVP", "OVH VPS-3", ["6 vCPU · 12 GB · 100 GB NVMe", "Caddy + Docker Compose", "Console · API · worker · Temporal", "PostgreSQL · Redis · Radar · Fly-Brain"], "54.58 PLN gross / month", "operational"),
        (800, "PHASE 2 · VERTICAL SCALE", "OVH VPS-4", ["8 vCPU · 24 GB · 200 GB NVMe", "Same images, domain and volumes", "One-click resource upgrade", "More workflow and agent headroom"], "104.65 PLN gross / month", "platform"),
        (1530, "PHASE 3 · SERVICE SPLIT", "Independent compute and state", ["Two application/worker nodes", "Managed PostgreSQL and Redis", "Load balancer + private network", "Object storage + off-site backup"], "Scale when uptime matters", "external"),
        (2260, "PHASE 4 · PRIVATE SAAS", "High-availability platform", ["Autoscaled API and worker pools", "Temporal Cloud / HA namespace", "Regional database recovery", "WAF · KMS · identity · observability"], "Release gates and SLOs", "planned"),
    ]
    for x, kicker, title_value, lines, cost, kind in stages:
        card(p, x, 410, 660, 350, kicker, title_value, lines, kind, cost)
    flow(p, "M730 585H800", "flow-green")
    flow(p, "M1460 585H1530", "flow-green")
    flow(p, "M2190 585H2260", "flow-green")

    text(p, 70, 840, "EXTENSION TRIGGERS", "section")
    triggers = [
        (70, "Capacity", "RAM > 75% or recurring swap", "Move from VPS-3 to VPS-4"),
        (565, "Execution", "Queue delay > 60 seconds", "Add an independent worker node"),
        (1060, "Data", "Disk > 65% or DB p95 > 250 ms", "Move PostgreSQL to managed state"),
        (1555, "Availability", "External users or uptime SLO", "Add load balancer and two app nodes"),
        (2050, "Scale", "25 organizations / 50 workflows", "Adopt certified SaaS topology"),
        (2545, "Recovery", "RPO/RTO becomes contractual", "Cross-region restore and failover"),
    ]
    for x, kicker, title_value, line in triggers:
        card(p, x, 865, 405, 170, kicker, title_value, [line], "neutral")

    text(p, 70, 1115, "PORTABILITY RULES", "section")
    rules = [
        (70, "Images", ["Build signed multi-architecture containers in CI;", "servers only pull immutable tags."]),
        (640, "State", ["Keep PostgreSQL, Temporal state and artifacts", "outside replaceable application containers."]),
        (1210, "Configuration", ["Use environment and secret references; keep", "provider-specific values out of domain code."]),
        (1780, "Recovery", ["Send encrypted logical database backups to storage", "outside the primary provider."]),
        (2350, "Identity", ["Keep organization IDs, device keys and the public", "control domain stable through migrations."]),
    ]
    for x, kicker, lines in rules:
        card(p, x, 1140, 510, 180, kicker, kicker + " boundary", lines, "operational")

    rect(p, 70, 1370, 2860, 75, "lane", 16)
    text(p, 105, 1417, "The application remains portable: Docker + PostgreSQL + Redis + Temporal. OVH is the cost-optimized starting point; GCP Terraform remains the managed-cloud target.", "body")
    text(p, 2900, 1417, "2026-09", "tiny", "end")
    save(p, "11-scalable-deployment-path.svg")


if __name__ == "__main__":
    full_architecture()
    scaling_architecture()
    print("Generated architecture SVGs in", OUT)
