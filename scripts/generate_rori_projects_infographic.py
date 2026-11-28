#!/usr/bin/env python3
"""Generate a source- and saved-record-based overview of created Rori projects."""

from html import escape
from pathlib import Path
import json
import re


ROOT = Path(__file__).resolve().parents[1]
OUT = ROOT / "docs/assets/projects"
WIDTH, HEIGHT = 2800, 2240
REVIEW_DATE = "2026-11-24"
REVISION = "f811e40"

# Only non-sensitive portfolio fields from the inspected saved project snapshot
# are retained. Regeneration does not require private runtime files or secrets.
SNAPSHOT = ".paro/restart-20261111/projects.json"
GROUPS = [
    {"id": "research", "title": "Research & intelligence", "color": "#347775", "summary": "Observe, investigate and develop evidence"},
    {"id": "build", "title": "Capture & build", "color": "#ac6543", "summary": "Turn information and ideas into useful work"},
    {"id": "govern", "title": "Protect & execute", "color": "#596b91", "summary": "Investigate risk and verify external effects"},
]
PROJECTS = [
    {"ref": "PRJ-001", "name": "Rori v1.0", "group": "platform", "source": "web/package.json", "version_kind": "console", "purpose": "Shared control plane for durable, reviewed agent work.", "built": ["Project context · tasks · models · budgets", "Human approvals · Alien handoffs · audit"], "saved_stage": "testing", "saved_deployment": "online", "saved_date": "2026-11-11", "documentation": "README.md"},
    {"ref": "PRJ-003", "name": "World Future Radar", "group": "research", "source": "web/radar/package.json", "purpose": "Follow science, technology and emerging developments.", "built": ["Science library, source checks and editorial reviews", "Forecast catalog, revisions and publication controls"], "saved_stage": "review", "saved_deployment": "online", "saved_date": "2026-11-11", "documentation": "docs/world-future-radar.md"},
    {"ref": "PRJ-004", "name": "Fly-Brain NeuroAI", "group": "research", "source": "web/fly-brain/server.mjs", "purpose": "Map neuroscience and AI ideas in a shared workspace.", "built": ["Persisted ideas, editing, import and export", "Version checks and continuation across browsers"], "saved_stage": "ready", "saved_deployment": "online", "saved_date": "2026-11-11", "documentation": "docs/fly-brain.md"},
    {"ref": "PRJ-006", "name": "Investment Idea Lab", "group": "research", "source": "web/investment-lab/package.json", "purpose": "Examine investment hypotheses, evidence and downside.", "built": ["Strategy library, market/news views and idea cards", "Read-only adapters and tracked research tasks"], "saved_stage": "review", "saved_deployment": "online", "saved_date": "2026-11-11", "documentation": "docs/investment-idea-lab.md"},
    {"ref": "PRJ-010", "name": "Citizen Scientist Lab", "group": "research", "source": "web/scientist-lab/package.json", "purpose": "Develop reproducible studies and research outputs.", "built": ["Research records, protocols and local experiments", "Markdown / LaTeX writing, files and bibliography"], "saved_stage": "ready", "saved_deployment": "online", "saved_date": "2026-11-11", "documentation": "docs/citizen-scientist-lab.md"},
    {"ref": "PRJ-005", "name": "Telegram Intelligence Inbox", "group": "build", "source": "web/inbox/package.json", "purpose": "Keep useful Telegram messages searchable and traceable.", "built": ["Polling bot, source history and manual tags", "Keyword search and frozen Markdown exports"], "saved_stage": "development", "saved_deployment": "online", "saved_date": "2026-11-11", "documentation": "docs/telegram-inbox-pilot.md"},
    {"ref": "PRJ-009", "name": "IncomeManager", "group": "build", "source": "web/income-manager/package.json", "purpose": "Turn income opportunities into reviewable experiments.", "built": ["Opportunity scenarios, tasks and pilot evidence", "Gated digital storefront and payment integration"], "saved_stage": "ready", "saved_deployment": "online", "saved_date": "2026-11-11", "documentation": "docs/income-manager.md"},
    {"ref": "PRJ-012", "name": "Mobile App Studio", "group": "build", "source": "web/mobile-studio/package.json", "purpose": "Assess mobile ideas and hand off approved prototypes.", "built": ["Saved ideas, scoped assessments and exact decisions", "Implementation handoffs and release prerequisites"], "saved_stage": "review", "saved_deployment": "online", "saved_date": "2026-11-11", "documentation": "docs/mobile-app-studio.md"},
    {"ref": "PRJ-013", "name": "Agent Plugin Studio", "group": "build", "source": "web/plugin-studio/package.json", "purpose": "Shape agent skills, connectors and plugin projects.", "built": ["Idea board, reviewed prompts and tracked work", "Deployment plans and Health Sentinel library"], "saved_stage": "review", "saved_deployment": "online", "saved_date": "2026-11-11", "documentation": "docs/agent-plugin-studio.md"},
    {"ref": "PRJ-023", "name": "CyberGuard", "group": "govern", "source": "web/cyberguard/server.mjs", "purpose": "Investigate security observations and scoped protection.", "built": ["Events, cases, evidence and agent investigations", "Approved gateway policies and signed receipts"], "saved_stage": None, "saved_deployment": None, "saved_date": "2026-11-15", "evidence_label": "Evidence: local operational foundation · 15 Nov", "creation_evidence": "artifacts/cyberguard-20261114/summary.json", "documentation": "docs/cyberguard.md"},
    {"ref": "PRJ-014", "name": "AgentReconcile", "group": "govern", "source": "agentreconcile/cmd/agentreconcile/main.go", "purpose": "Establish whether an agent's business action happened.", "built": ["Durable operation journal and outcome verification", "GitHub ticket / Stripe refund connector code"], "saved_stage": "review", "saved_deployment": "not_deployed", "saved_date": "2026-11-11", "documentation": "agentreconcile/README.md"},
]

STYLE = """
text { font-family: Arial, 'Helvetica Neue', sans-serif; fill: #193735; }
.eyebrow { font-size: 22px; font-weight: 700; letter-spacing: 3px; fill: #5c6e64; }
.hero { font-size: 78px; font-weight: 700; letter-spacing: -1.8px; }
.subtitle { font-size: 28px; fill: #53675d; }
.hub-ref { font-size: 21px; font-weight: 700; letter-spacing: 1.3px; fill: #c1dcd0; }
.hub-title { font-size: 43px; font-weight: 700; fill: #ffffff; }
.hub-body { font-size: 28px; fill: #edf4ef; }
.group-name { font-size: 35px; font-weight: 700; }
.group-sub { font-size: 24px; fill: #53675d; }
.ref { font-size: 20px; font-weight: 700; letter-spacing: 1.5px; fill: #5c6e64; }
.version { font-size: 20px; font-weight: 700; letter-spacing: .6px; fill: #53675d; }
.project-title { font-size: 34px; font-weight: 700; letter-spacing: -.3px; }
.purpose { font-size: 26px; fill: #435f54; }
.feature { font-size: 25px; }
.saved { font-size: 22px; fill: #53675d; }
.note-title { font-size: 32px; font-weight: 700; }
.note { font-size: 26px; fill: #435f54; }
.footer { font-size: 23px; fill: #53675d; }
.line { stroke: #8aa497; stroke-width: 2.6; fill: none; }
"""


def code_version(relative):
    path = ROOT / relative
    if path.suffix == ".json":
        return json.loads(path.read_text())["version"]
    pattern = r'''(?:VERSION|version)\s*=\s*["']([^"']+)["']'''
    match = re.search(pattern, path.read_text())
    if not match:
        raise ValueError(f"Version not found in {relative}")
    return match.group(1)


class Drawing:
    def __init__(self):
        self.parts = []

    def text(self, x, y, content, cls, end=False):
        anchor = ' text-anchor="end"' if end else ""
        self.parts.append(f'<text x="{x}" y="{y}" class="{cls}"{anchor}>{escape(content)}</text>')

    def rect(self, x, y, w, h, fill, stroke="none", radius=12):
        self.parts.append(f'<rect x="{x}" y="{y}" width="{w}" height="{h}" rx="{radius}" fill="{fill}" stroke="{stroke}" stroke-width="1.6"/>')

    def node_start(self, ref, x, y, w, h, fill, stroke):
        self.parts.append(f'<g data-node="{ref}">')
        self.rect(x, y, w, h, fill, stroke)

    def node_end(self):
        self.parts.append('</g>')

    def project(self, project, x, y, color):
        w, h = 864, 284
        self.node_start(project["ref"], x, y, w, h, "#ffffff", "#d1d9ce")
        self.rect(x + 1, y + 1, w - 2, 5, color, radius=2)
        self.text(x + 26, y + 35, project["ref"], "ref")
        self.text(x + w - 26, y + 35, f'CODE v{project["code_version"]}', "version", end=True)
        self.text(x + 26, y + 83, project["name"], "project-title")
        self.text(x + 26, y + 125, project["purpose"], "purpose")
        for i, line in enumerate(project["built"]):
            self.text(x + 26, y + 173 + i * 34, line, "feature")
        self.parts.append(f'<line x1="{x+26}" y1="{y+230}" x2="{x+w-26}" y2="{y+230}" stroke="#e0e5dc" stroke-width="1.4"/>')
        if project.get("evidence_label"):
            saved = project["evidence_label"]
        else:
            stage = project["saved_stage"]
            deployment = "local online" if project["saved_deployment"] == "online" else "not deployed"
            saved = f"Saved stage: {stage} · {deployment}"
        self.text(x + 26, y + 263, saved, "saved")
        self.node_end()

    def note_lines(self, x, y, title, lines):
        self.parts.append(f'<line x1="{x}" y1="{y-25}" x2="{x}" y2="{y+50+38*len(lines)}" stroke="#9aac9d" stroke-width="4"/>')
        self.text(x + 24, y, title, "note-title")
        for i, line in enumerate(lines):
            self.text(x + 24, y + 53 + i * 38, line, "note")


def main():
    OUT.mkdir(parents=True, exist_ok=True)
    assert len({p["ref"] for p in PROJECTS}) == 11
    for p in PROJECTS:
        p["code_version"] = code_version(p["source"])
        if p["ref"] != "PRJ-023":
            p["creation_evidence"] = SNAPSHOT
        assert (ROOT / p["documentation"]).exists()
    d = Drawing()
    d.rect(0, 0, WIDTH, 220, "#eaf0e7", radius=0)
    d.text(72, 52, "RORI  /  CREATED PROJECTS", "eyebrow")
    d.text(72, 138, "11 created projects. One connected portfolio.", "hero")
    d.text(74, 190, "An overview of the products, research workspaces and execution services already created · reviewed 24 November 2026", "subtitle")

    platform = PROJECTS[0]
    d.node_start(platform["ref"], 740, 260, 1320, 228, "#214f45", "#214f45")
    d.text(778, 299, f'PRJ-001  ·  CONSOLE CODE v{platform["code_version"]}  ·  SAVED STAGE: TESTING', "hub-ref")
    d.text(778, 354, "Rori · the shared agent control plane", "hub-title")
    d.text(778, 402, "Durable work · reviewed handoffs · human approvals", "hub-body")
    d.text(778, 446, "Project context · model routing · budgets · tenant records · audit", "hub-body")
    d.node_end()

    centers = [504, 1400, 2296]
    d.parts.append('<path d="M1400 488 V570 M504 570 H2296" class="line"/>')
    d.text(1025, 545, "PROJECT-SCOPED WORK AND RECORDS", "ref")
    for center in centers:
        d.parts.append(f'<path d="M{center} 570 V607" class="line" marker-end="url(#arrow)"/>')

    for col, group in enumerate(GROUPS):
        x = 72 + col * 896
        d.rect(x, 631, 7, 49, group["color"], radius=1)
        d.text(x + 23, 655, group["title"], "group-name")
        d.text(x + 23, 691, group["summary"], "group-sub")
        for row, project in enumerate(p for p in PROJECTS if p["group"] == group["id"]):
            d.project(project, x, 729 + row * 308, group["color"])

    d.note_lines(1864, 1415, "One common operating layer", ["Each project keeps its own purpose and scope.", "Rori tracks context, work and review.", "Project apps use authenticated records.", "AgentReconcile is an optional action service.", "CyberGuard uses configured observations."])
    d.note_lines(1864, 1765, "Evidence behind this overview", ["Versions come from the checked-out code.", "Saved stages are from 11 November 2026.", "CyberGuard records were added 14–15 Nov.", "Live project status could not be refreshed."])

    d.parts.append('<line x1="72" y1="2021" x2="2728" y2="2021" stroke="#cdd8cc" stroke-width="1.7"/>')
    d.text(72, 2073, "INVENTORY", "eyebrow")
    d.text(285, 2073, "1 shared platform  +  4 research projects  +  4 capture/build projects  +  2 protection/execution projects", "footer")
    d.text(72, 2122, "Created-project evidence: 10 active records in the 11 Nov snapshot + CyberGuard PRJ-023 in the 14–15 Nov delivery records.", "footer")
    d.text(72, 2163, "Archived acceptance fixtures are excluded. Saved ‘ready’ and ‘online’ labels describe dated project records, not production certification or current uptime.", "footer")
    d.text(2728, 2210, f"RORI  ·  PROJECT OVERVIEW  ·  {REVIEW_DATE}  ·  {REVISION}", "ref", end=True)

    svg = f'''<svg xmlns="http://www.w3.org/2000/svg" width="{WIDTH}" height="{HEIGHT}" viewBox="0 0 {WIDTH} {HEIGHT}" role="img" aria-labelledby="title description">
<title id="title">Rori — overview of 11 created projects</title>
<desc id="description">Rori is the shared control plane. Research projects are World Future Radar, Fly-Brain NeuroAI, Investment Idea Lab and Citizen Scientist Lab. Capture and build projects are Telegram Intelligence Inbox, IncomeManager, Mobile App Studio and Agent Plugin Studio. Protection and execution projects are CyberGuard and AgentReconcile. Each project lists implemented features, source-code version and dated recorded status.</desc>
<defs><style>{STYLE}</style><marker id="arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="8" markerHeight="8" orient="auto"><path d="M0 1 L9 5 L0 9" fill="none" stroke="#8aa497" stroke-width="1.7"/></marker></defs>
<rect width="{WIDTH}" height="{HEIGHT}" fill="#f8f8f2"/>
{chr(10).join(d.parts)}
</svg>
'''
    filename = "rori-projects-overview.svg"
    (OUT / filename).write_text(svg, encoding="utf-8")
    manifest = {"title": "Rori — created projects overview", "review_date": REVIEW_DATE, "revision": REVISION, "width": WIDTH, "height": HEIGHT, "poster": filename, "created_project_count": len(PROJECTS), "groups": GROUPS, "projects": PROJECTS, "evidence_basis": "10 active records in saved snapshot of 2026-11-11 plus CyberGuard PRJ-023 creation/delivery evidence of 2026-11-14/15; source reviewed 2026-11-24", "live_status": "Project records were not refreshed from a live API; current project uptime is not asserted."}
    (OUT / "project-inventory.json").write_text(json.dumps(manifest, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")
    print(f"Generated {filename}: {WIDTH} × {HEIGHT}; {len(PROJECTS)} created projects")


if __name__ == "__main__":
    main()
