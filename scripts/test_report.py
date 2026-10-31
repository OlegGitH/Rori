#!/usr/bin/env python3
"""Run the JARVIS verification layers and publish durable HTML reports."""

from __future__ import annotations

import argparse
from collections import deque
import queue
import signal
import tempfile
import threading
import uuid
import html
import json
import os
import re
import shlex
import subprocess
import sys
import time
from datetime import datetime
from pathlib import Path
from typing import Any

ROOT = Path(__file__).resolve().parent.parent
DEFAULT_OUTPUT = ROOT / "artifacts" / "test-reports"
ANSI = re.compile(r"\x1b\[[0-?]*[ -/]*[@-~]")

FULL_STAGES = [
    ("go-unit", "Go unit and race", "Unit", ["make", "unit"], ROOT),
    ("go-vet", "Go static analysis", "Quality", ["make", "vet"], ROOT),
    ("web-unit", "Web unit and coverage", "Unit", ["npm", "run", "test:unit:coverage", "--", "--maxWorkers=2"], ROOT / "web"),
    ("web-types", "TypeScript", "Quality", ["npm", "run", "typecheck"], ROOT / "web"),
    ("radar-types", "Radar TypeScript", "Quality", ["npm", "run", "typecheck"], ROOT / "web" / "radar"),
    ("web-lint", "ESLint", "Quality", ["npm", "run", "lint"], ROOT / "web"),
    ("web-build", "Next.js production build", "Build", ["npm", "run", "build"], ROOT / "web"),
    ("radar-build", "Radar production build", "Build", ["npm", "run", "build"], ROOT / "web" / "radar"),
    ("smoke", "Running-stack smoke", "Smoke", ["make", "smoke"], ROOT),
    ("integration", "PostgreSQL and Temporal recovery", "Integration", ["make", "integration"], ROOT),
    ("e2e", "Browser end-to-end", "E2E", ["make", "e2e"], ROOT),
]

# Separate applications have separate contracts. Running only the console must
# never silently stand in for checking the portfolio.
FULL_STAGES += [
    ("release-controls", "Release and runner controls", "Unit", ["python3", "-m", "unittest", "discover", "-s", "scripts/tests"], ROOT),
    ("docs-check", "Published documentation consistency", "Quality", ["node", "scripts/sync-web-docs.mjs", "--check"], ROOT),
    ("ci-pins", "Immutable CI dependencies", "Quality", ["python3", "scripts/check_ci_pins.py"], ROOT),
    ("radar-unit", "Radar unit", "Unit", ["npm", "run", "test:unit", "--", "--maxWorkers=2"], ROOT / "web/radar"),
    ("fly-contracts", "Fly-Brain unit, server and browser fixtures", "Integration", ["node", "--test", "workspace.test.mjs", "server.test.mjs", "browser.test.mjs"], ROOT / "web/fly-brain"),
    ("inbox-unit", "Telegram Inbox server contracts", "Unit", ["npm", "test"], ROOT / "web/inbox"),
    ("plugin-health", "Plugin health-sentinel contracts", "Unit", ["npm", "run", "test:health-sentinel"], ROOT / "web/plugin-studio"),
    ("reconcile-unit", "AgentReconcile unit", "Unit", ["make", "test"], ROOT / "agentreconcile"),
    ("reconcile-vet", "AgentReconcile static analysis", "Quality", ["go", "vet", "./..."], ROOT / "agentreconcile"),
]
for application in ("investment-lab", "income-manager", "scientist-lab", "mobile-studio", "plugin-studio"):
    FULL_STAGES += [
        (application + "-unit", application + " unit", "Unit", ["npm", "test", "--", "--maxWorkers=2"], ROOT / "web" / application),
        (application + "-types", application + " TypeScript", "Quality", ["npm", "run", "typecheck"], ROOT / "web" / application),
        (application + "-build", application + " build", "Build", ["npm", "run", "build"], ROOT / "web" / application),
        (application + "-browser", application + " browser", "E2E", ["npm", "run", "test:e2e"], ROOT / "web" / application),
    ]

QUICK_IDS = {"go-unit", "go-vet", "web-unit", "web-types", "radar-types", "web-lint", "smoke"}


def clean(value: str) -> str:
    return ANSI.sub("", value).replace("\r", "")


def shell_command(values: list[str]) -> str:
    return " ".join(shlex.quote(value) for value in values)


def duration(seconds: float | int | None) -> str:
    if seconds is None:
        return "—"
    seconds = max(0, int(round(seconds)))
    minutes, seconds = divmod(seconds, 60)
    hours, minutes = divmod(minutes, 60)
    if hours:
        return f"{hours}h {minutes:02d}m {seconds:02d}s"
    if minutes:
        return f"{minutes}m {seconds:02d}s"
    return f"{seconds}s"


def overall_status(stages: list[dict[str, Any]]) -> str:
    statuses = {stage["status"] for stage in stages}
    if "running" in statuses:
        return "running"
    if "failed" in statuses:
        return "failed"
    if "canceled" in statuses:
        return "canceled"
    if statuses <= {"passed", "skipped"} and "passed" in statuses:
        return "passed"
    return "pending"


def atomic_text(path: Path, value: str) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    temporary = None
    try:
        with tempfile.NamedTemporaryFile(mode="w", encoding="utf-8", dir=path.parent, prefix="." + path.name, delete=False) as stream:
            temporary = Path(stream.name)
            stream.write(value)
        temporary.replace(path)
    finally:
        if temporary is not None and temporary.exists():
            temporary.unlink()


def report_document(run: dict[str, Any]) -> str:
    status = overall_status(run["stages"])
    completed = [stage for stage in run["stages"] if stage["status"] in {"passed", "failed", "canceled"}]
    passed = sum(stage["status"] == "passed" for stage in run["stages"])
    failed = sum(stage["status"] == "failed" for stage in run["stages"])
    total_seconds = sum(float(stage.get("duration_seconds") or 0) for stage in completed)
    generated = datetime.now().astimezone().strftime("%Y-%m-%d %H:%M:%S %Z")
    refresh = '<meta http-equiv="refresh" content="5">' if status in {"pending", "running"} else ""
    cards: list[str] = []
    for stage in run["stages"]:
        output = stage.get("output", "")
        if len(output) > 300_000:
            output = "… output truncated in HTML; open the complete log below …\n" + output[-300_000:]
        command = shell_command(stage["command"])
        log_link = f' · <a href="logs/{html.escape(stage["id"])}.log">complete log</a>' if stage["status"] not in {"pending"} else ""
        cards.append(f"""
        <article class="stage {html.escape(stage['status'])}" data-status="{html.escape(stage['status'])}">
          <header><div><span class="category">{html.escape(stage['category'])}</span><h2>{html.escape(stage['name'])}</h2></div><span class="badge">{html.escape(stage['status'])}</span></header>
          <div class="facts"><span><b>Duration</b>{duration(stage.get('duration_seconds'))}</span><span><b>Exit code</b>{html.escape(str(stage.get('exit_code', '—')))}</span><span><b>Working directory</b>{html.escape(stage['working_directory'])}</span></div>
          <code class="command">$ {html.escape(command)}</code>
          <details {'open' if stage['status'] in {'failed', 'running', 'canceled'} else ''}><summary>Console output{log_link}</summary><pre>{html.escape(output or 'No output recorded.')}</pre></details>
        </article>""")
    run_json = json.dumps({"run_id": run["run_id"], "status": status, "scope": run["scope"], "passed": passed, "failed": failed, "duration": duration(total_seconds)}).replace("<", "\\u003c").replace(">", "\\u003e").replace("&", "\\u0026")
    return f"""<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">{refresh}
<title>JARVIS Test Report · {html.escape(run['run_id'])}</title>
<style>
:root{{--navy:#0b1424;--blue:#2563eb;--green:#059669;--red:#dc2626;--amber:#d97706;--gray:#64748b;--line:#dce2ea;--surface:#f4f6f8}}*{{box-sizing:border-box}}body{{margin:0;background:var(--surface);color:#172033;font:14px/1.5 ui-sans-serif,system-ui,-apple-system,BlinkMacSystemFont,"Segoe UI",sans-serif}}.top{{background:var(--navy);color:white;padding:24px max(24px,calc((100vw - 1180px)/2))}}.brand{{font-size:11px;font-weight:800;letter-spacing:.18em;text-transform:uppercase;color:#8ba3c7}}h1{{margin:5px 0 4px;font-size:26px}}.subtitle{{color:#aab9ce}}main{{max-width:1180px;margin:auto;padding:24px}}.summary{{display:grid;grid-template-columns:2fr repeat(4,1fr);gap:12px;margin-bottom:20px}}.metric,.stage{{background:white;border:1px solid var(--line);border-radius:10px;box-shadow:0 1px 2px #0f172a0a}}.metric{{padding:16px}}.metric small,.facts b,.category{{display:block;color:var(--gray);font-size:10px;font-weight:800;letter-spacing:.09em;text-transform:uppercase}}.metric strong{{display:block;margin-top:3px;font-size:21px}}.overall strong{{text-transform:uppercase}}.overall.passed{{border-left:4px solid var(--green)}}.overall.failed{{border-left:4px solid var(--red)}}.overall.running{{border-left:4px solid var(--blue)}}.controls{{display:flex;gap:8px;align-items:center;margin:0 0 14px}}button,a.action{{border:1px solid var(--line);border-radius:6px;background:white;padding:8px 11px;color:#334155;font:600 12px inherit;text-decoration:none;cursor:pointer}}button:hover,a.action:hover{{border-color:#93a4ba}}.controls span{{margin-left:auto;color:var(--gray);font-size:12px}}.stages{{display:grid;gap:12px}}.stage{{overflow:hidden;border-left:4px solid #94a3b8}}.stage.passed{{border-left-color:var(--green)}}.stage.failed{{border-left-color:var(--red)}}.stage.running{{border-left-color:var(--blue)}}.stage.canceled{{border-left-color:var(--amber)}}.stage>header{{display:flex;align-items:center;justify-content:space-between;padding:15px 17px;border-bottom:1px solid #edf0f4}}h2{{margin:2px 0 0;font-size:16px}}.badge{{border-radius:999px;background:#eef2f7;padding:4px 9px;font-size:10px;font-weight:900;text-transform:uppercase}}.passed .badge{{background:#e8f7f1;color:#047857}}.failed .badge{{background:#feecec;color:#b91c1c}}.running .badge{{background:#eaf2ff;color:#1d4ed8}}.canceled .badge{{background:#fff5e6;color:#b45309}}.facts{{display:grid;grid-template-columns:130px 100px 1fr;gap:15px;padding:12px 17px;color:#475569;font-size:12px}}.command{{display:block;margin:0 17px 14px;padding:9px 11px;border-radius:6px;background:#0f172a;color:#dbeafe;font-size:11px;overflow:auto}}details{{border-top:1px solid #edf0f4}}summary{{padding:11px 17px;cursor:pointer;color:#475569;font-size:12px;font-weight:700}}summary a{{color:var(--blue)}}pre{{max-height:520px;margin:0;padding:15px 17px;overflow:auto;background:#08111f;color:#cbd5e1;font:11px/1.55 ui-monospace,SFMono-Regular,Menlo,monospace;white-space:pre-wrap}}footer{{padding:22px 0;color:#64748b;font-size:11px;text-align:center}}@media(max-width:780px){{.summary{{grid-template-columns:1fr 1fr}}.overall{{grid-column:1/-1}}.facts{{grid-template-columns:1fr}}}}
</style></head><body>
<div class="top"><div class="brand">JARVIS · Verification Control</div><h1>Test Run Report</h1><div class="subtitle">Run {html.escape(run['run_id'])} · {html.escape(run['scope'])} scope · started {html.escape(run['started_at'])}</div></div>
<main><section class="summary"><div class="metric overall {status}"><small>Overall status</small><strong>{status}</strong></div><div class="metric"><small>Passed</small><strong>{passed}</strong></div><div class="metric"><small>Failed</small><strong>{failed}</strong></div><div class="metric"><small>Stages</small><strong>{len(completed)} / {len(run['stages'])}</strong></div><div class="metric"><small>Duration</small><strong>{duration(total_seconds)}</strong></div></section>
<div class="controls"><button onclick="setDetails(true)">Expand logs</button><button onclick="setDetails(false)">Collapse logs</button><button onclick="copySummary()">Copy summary</button><a class="action" href="../index.html">All runs</a><span>Updated {generated}</span></div>
<section class="stages">{''.join(cards)}</section><footer>Generated by scripts/test_report.py · full logs and machine-readable results are stored beside this report.</footer></main>
<script>const summary={run_json};function setDetails(value){{document.querySelectorAll('details').forEach(x=>x.open=value)}}async function copySummary(){{await navigator.clipboard.writeText(`JARVIS test ${{summary.run_id}}: ${{summary.status}} · ${{summary.passed}} passed · ${{summary.failed}} failed · ${{summary.duration}}`)}}</script>
</body></html>"""


def index_document(output_root: Path) -> str:
    runs: list[dict[str, Any]] = []
    for path in output_root.glob("*/results.json"):
        try:
            item = json.loads(path.read_text(encoding="utf-8"))
            item["status"] = overall_status(item["stages"])
            item["duration_seconds"] = sum(float(stage.get("duration_seconds") or 0) for stage in item["stages"])
            runs.append(item)
        except (OSError, ValueError, KeyError):
            continue
    runs.sort(key=lambda item: item.get("started_at", ""), reverse=True)
    rows = "".join(
        f'<tr><td><a href="{html.escape(item["run_id"])}/report.html">{html.escape(item["run_id"])}</a></td><td>{html.escape(item["scope"])}</td><td><span class="status {html.escape(item["status"])}">{html.escape(item["status"])}</span></td><td>{sum(stage["status"] == "passed" for stage in item["stages"])} / {len(item["stages"])}</td><td>{duration(item["duration_seconds"])}</td><td>{html.escape(item["started_at"])}</td></tr>'
        for item in runs
    ) or '<tr><td colspan="6">No test runs have been recorded.</td></tr>'
    return f"""<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>JARVIS Test Runs</title><style>body{{margin:0;background:#f4f6f8;color:#172033;font:14px/1.5 system-ui,sans-serif}}header{{background:#0b1424;color:white;padding:26px max(24px,calc((100vw - 1120px)/2))}}header small{{color:#8ba3c7;font-weight:800;letter-spacing:.15em;text-transform:uppercase}}h1{{margin:5px 0 0}}main{{max-width:1120px;margin:auto;padding:24px}}table{{width:100%;border-collapse:collapse;background:white;border:1px solid #dce2ea;border-radius:10px;overflow:hidden}}th,td{{padding:13px 15px;border-bottom:1px solid #e8edf2;text-align:left}}th{{background:#f8fafc;color:#64748b;font-size:10px;text-transform:uppercase;letter-spacing:.08em}}a{{color:#2563eb;font-weight:700;text-decoration:none}}.status{{padding:4px 8px;border-radius:999px;background:#eef2f7;font-size:10px;font-weight:900;text-transform:uppercase}}.passed{{background:#e8f7f1;color:#047857}}.failed{{background:#feecec;color:#b91c1c}}.running{{background:#eaf2ff;color:#1d4ed8}}@media(max-width:760px){{main{{padding:12px;overflow:auto}}table{{min-width:760px}}}}</style></head><body><header><small>JARVIS · Verification Control</small><h1>Test Run History</h1></header><main><table><thead><tr><th>Run</th><th>Scope</th><th>Status</th><th>Passed</th><th>Duration</th><th>Started</th></tr></thead><tbody>{rows}</tbody></table></main></body></html>"""


def publish(run: dict[str, Any], output_root: Path, run_dir: Path) -> None:
    run["status"] = overall_status(run["stages"])
    atomic_text(run_dir / "results.json", json.dumps(run, indent=2) + "\n")
    document = report_document(run)
    atomic_text(run_dir / "report.html", document)
    target = html.escape(run["run_id"] + "/report.html", quote=True)
    atomic_text(output_root / "latest.html", '<!doctype html><meta charset="utf-8"><meta http-equiv="refresh" content="0;url=' + target + '"><title>Latest Rori test report</title><a href="' + target + '">Open latest run</a>')
    atomic_text(output_root / "index.html", index_document(output_root))


def terminate_stage(process: subprocess.Popen) -> None:
    """Stop the process tree owned by this stage, including stdout-holding children."""
    if os.name == "posix":
        try:
            os.killpg(process.pid, signal.SIGTERM)
        except (ProcessLookupError, PermissionError):
            pass
        try:
            process.wait(timeout=2)
        except subprocess.TimeoutExpired:
            pass
        try:
            os.killpg(process.pid, signal.SIGKILL)
        except (ProcessLookupError, PermissionError):
            pass
    elif process.poll() is None:
        subprocess.run(["taskkill", "/PID", str(process.pid), "/T", "/F"], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    try:
        process.wait(timeout=5)
    except subprocess.TimeoutExpired:
        pass


def execute_stage(stage: dict[str, Any], run: dict[str, Any], output_root: Path, run_dir: Path) -> None:
    stage["status"] = "running"
    stage["started_at"] = datetime.now().astimezone().isoformat(timespec="seconds")
    publish(run, output_root, run_dir)
    started = time.monotonic()
    environment = os.environ.copy()
    environment.pop("MAKEFLAGS", None)
    environment.pop("MFLAGS", None)
    environment.setdefault("PLAYWRIGHT_HTML_OPEN", "never")
    tail: deque[str] = deque()
    size = 0
    log_path = run_dir / "logs" / (stage["id"] + ".log")
    log_path.parent.mkdir(parents=True, exist_ok=True)
    print(f"\n[{stage['category']}] {stage['name']}", flush=True)
    print(f"$ {shell_command(stage['command'])}", flush=True)
    process = None
    reader = None
    stop_reader = threading.Event()
    with log_path.open("w", encoding="utf-8") as log:
        def append(value: str) -> None:
            nonlocal size
            log.write(value)
            log.flush()
            print(value, end="", flush=True)
            tail.append(value)
            size += len(value)
            while size > 300_000 and len(tail) > 1:
                size -= len(tail.popleft())
        try:
            process = subprocess.Popen(stage["command"], cwd=stage["working_directory"], env=environment,
                                       stdout=subprocess.PIPE, stderr=subprocess.STDOUT, start_new_session=os.name == "posix")
            assert process.stdout is not None
            chunks: queue.Queue = queue.Queue(maxsize=32)
            def read_output() -> None:
                try:
                    while not stop_reader.is_set():
                        data = process.stdout.read1(4096)
                        if not data:
                            break
                        while not stop_reader.is_set():
                            try:
                                chunks.put(data.decode("utf-8", errors="replace"), timeout=0.1)
                                break
                            except queue.Full:
                                continue
                finally:
                    while not stop_reader.is_set():
                        try:
                            chunks.put(None, timeout=0.1)
                            break
                        except queue.Full:
                            continue
            reader = threading.Thread(target=read_output, daemon=True)
            reader.start()
            deadline = started + stage.get("timeout_seconds", 1200)
            timed_out = False
            while True:
                remaining = deadline - time.monotonic()
                if remaining <= 0:
                    timed_out = True
                    terminate_stage(process)
                    append("\nStage timed out; process-tree termination was requested.\n")
                    break
                try:
                    chunk = chunks.get(timeout=min(remaining, 0.25))
                except queue.Empty:
                    continue
                if chunk is None:
                    break
                append(chunk)
            exit_code = 124 if timed_out else process.wait(timeout=max(0.01, deadline-time.monotonic()))
            stage["exit_code"] = exit_code
            stage["status"] = "passed" if exit_code == 0 else "failed"
            stage["timed_out"] = timed_out
        except KeyboardInterrupt:
            if process is not None:
                terminate_stage(process)
            stage["status"], stage["exit_code"] = "canceled", 130
            append("\nCanceled by operator; process-tree termination was requested.\n")
            raise
        except (OSError, subprocess.TimeoutExpired) as error:
            if process is not None:
                terminate_stage(process)
            stage["exit_code"], stage["status"] = 127, "failed"
            append(str(error) + "\n")
        finally:
            stop_reader.set()
            if reader is not None:
                reader.join(timeout=1)
            cleanup_incomplete = reader is not None and reader.is_alive()
            stage["cleanup_incomplete"] = cleanup_incomplete
            if cleanup_incomplete:
                append("\nA remaining stdout owner could not be confirmed stopped; inspect the stage processes.\n")
            if process is not None and process.stdout is not None and not cleanup_incomplete:
                process.stdout.close()
            stage["duration_seconds"] = round(time.monotonic() - started, 3)
            stage["finished_at"] = datetime.now().astimezone().isoformat(timespec="seconds")
            stage["output"] = clean("".join(tail))[-300_000:]
            if log_path.stat().st_size > 300_000:
                stage["output"] = "Full output retained in the stage log; showing the final 300000 characters.\n" + stage["output"]
            publish(run, output_root, run_dir)


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--quick", action="store_true", help="run unit, quality, and smoke stages only")
    parser.add_argument("--output-root", type=Path, default=DEFAULT_OUTPUT)
    parser.add_argument("--stage-timeout", type=int, default=1200, help="maximum seconds per stage")
    args = parser.parse_args()
    if args.stage_timeout < 1:
        parser.error("stage timeout must be positive")
    scope = "quick" if args.quick else "full"
    selected = [stage for stage in FULL_STAGES if not args.quick or stage[0] in QUICK_IDS]
    now = datetime.now().astimezone()
    run_id = now.strftime("%Y%m%d-%H%M%S") + f"-{scope}-" + uuid.uuid4().hex[:8]
    output_root = args.output_root.resolve()
    run_dir = output_root / run_id
    stages = [{"id": identifier, "name": name, "category": category, "command": command, "working_directory": str(cwd), "status": "pending", "timeout_seconds": args.stage_timeout, "output": "", "exit_code": None, "duration_seconds": None} for identifier, name, category, command, cwd in selected]
    run: dict[str, Any] = {"schema_version": 1, "run_id": run_id, "scope": scope, "started_at": now.isoformat(timespec="seconds"), "finished_at": None, "status": "pending", "stages": stages}
    publish(run, output_root, run_dir)
    try:
        for stage in stages:
            execute_stage(stage, run, output_root, run_dir)
    except KeyboardInterrupt:
        for stage in stages:
            if stage["status"] == "running":
                stage["status"], stage["output"] = "canceled", stage["output"] + "\nCanceled by operator.\n"
            elif stage["status"] == "pending":
                stage["status"] = "skipped"
        run["finished_at"] = datetime.now().astimezone().isoformat(timespec="seconds")
        publish(run, output_root, run_dir)
        print(f"\nCanceled. Report: {run_dir / 'report.html'}", file=sys.stderr)
        return 130
    run["finished_at"] = datetime.now().astimezone().isoformat(timespec="seconds")
    publish(run, output_root, run_dir)
    status = overall_status(stages)
    print(f"\nJARVIS test run {status.upper()}")
    print(f"Report: {run_dir / 'report.html'}")
    print(f"History: {output_root / 'index.html'}")
    return 0 if status == "passed" else 1


if __name__ == "__main__":
    raise SystemExit(main())
