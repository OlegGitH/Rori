#!/usr/bin/env python3
"""Scoped Rori guest client. Works with any assistant able to call a CLI.
Requires Python 3.9+. No provider SDKs or administrator credentials.
"""
import argparse
import json
import os
from pathlib import Path
import re
import sys
import tempfile
import time
from urllib.error import HTTPError, URLError
from urllib.parse import urlsplit, quote
from urllib.request import Request, build_opener, HTTPRedirectHandler


class NoRedirect(HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


def request(path, method="GET", payload=None, headers=None):
    base = os.environ.get("RORI_API_URL", "http://127.0.0.1:8080").rstrip("/")
    url = urlsplit(base)
    if url.username or url.password or url.query or url.fragment or url.path not in ("", "/"):
        raise ValueError("Use the API origin URL without credentials, query or path")
    if url.scheme != "https" and not (url.scheme == "http" and url.hostname in ("localhost", "127.0.0.1", "::1")):
        raise ValueError("Remote API connections require HTTPS")
    token = os.environ.get("RORI_ALIEN_TOKEN", "")
    if not token.startswith("jv_alien_"):
        raise ValueError("Set RORI_ALIEN_TOKEN to your scoped guest token")
    req = Request(base + "/v1/alien" + path, data=None if payload is None else json.dumps(payload, allow_nan=False).encode(), method=method,
                  headers={"Authorization": "Bearer " + token, "Content-Type": "application/json", **(headers or {})})
    try:
        with build_opener(NoRedirect()).open(req, timeout=15) as response:
            raw = response.read(4 * 1024 * 1024 + 1)
            if len(raw) > 4 * 1024 * 1024:
                raise ValueError("Response exceeds the client limit")
            return json.loads(raw) if raw else None
    except HTTPError as error:
        # Never print request headers or bearer tokens.
        raise ValueError(f"JARVIS returned HTTP {error.code}; inspect task status, token expiry and lease ownership") from None
    except URLError:
        raise ValueError("JARVIS API is unreachable") from None


def claim_path(task):
    if not re.fullmatch(r"[A-Za-z0-9_-]{1,128}", task):
        raise ValueError("Invalid task ID")
    root = Path(os.environ.get("RORI_ALIEN_STATE_DIR", str(Path.home() / ".jarvis" / "alien")))
    root.mkdir(parents=True, exist_ok=True, mode=0o700)
    return root / (task + ".json")


def save_claim(task, claim):
    path = claim_path(task)
    fd, temp = tempfile.mkstemp(prefix=".claim-", dir=path.parent)
    try:
        with os.fdopen(fd, "w", encoding="utf-8") as stream:
            json.dump(claim, stream, indent=2)
        os.replace(temp, path)
    finally:
        if os.path.exists(temp):
            os.unlink(temp)


def lease(task):
    try:
        saved = json.loads(claim_path(task).read_text(encoding="utf-8"))
    except FileNotFoundError:
        raise ValueError("Claim this task first; its private lease file was not found") from None
    return saved["lease"]


def execute(args):
    if args.command == "tasks" and not getattr(args, "page", False) and (getattr(args, "cursor", "") or getattr(args, "limit", 100) != 100):
        raise ValueError("Use --page with --cursor or --limit; legacy tasks output is unchanged")
    if args.command == "tasks" and getattr(args, "page", False):
        limit = getattr(args, "limit", 100)
        cursor = getattr(args, "cursor", "")
        if limit < 1 or limit > 100 or len(cursor) > 4096:
            raise ValueError("Page size must be 1–100 and the cursor must be bounded")
        return request("/tasks/page?limit=" + str(limit) + ("&cursor=" + quote(cursor, safe="") if cursor else ""))
    if args.command in ("me", "tasks"):
        return request("/" + args.command)
    task = args.task
    path = "/tasks/" + quote(task, safe="")
    if args.command == "claim":
        result = request(path + "/claim", "POST", {})
        save_claim(task, result)
        # Lease stays in a private local file, not assistant chat output.
        return {"task": result["task"], "entries": result["entries"], "lease_saved": True}
    if args.command == "evidence":
        if not re.fullmatch(r"[A-Za-z0-9_-]{1,128}", args.task):
            raise ValueError("Invalid task ID")
        return request("/tasks/" + quote(args.task, safe="") + "/evidence", headers={"X-Alien-Lease": lease(args.task)})
    if args.command == "context":
        return request(path + "/context")
    if args.command in ("checkpoint", "report"):
        raw = Path(args.file).read_bytes()
        if len(raw) > 64000:
            raise ValueError("Progress file exceeds 64 KB")
        payload = json.loads(raw)
        if not isinstance(payload, dict):
            raise ValueError("Progress must be a JSON object")
        payload["lease"] = lease(task)
        payload["operation_key"] = args.key
        return request(path + "/" + args.command, "POST", payload)
    if args.command == "release":
        result = request(path + "/release", "POST", {"lease": lease(task)})
        try:
            claim_path(task).unlink()
        except FileNotFoundError:
            pass
        return result
    if args.command == "heartbeat":
        while True:
            result = request(path + "/heartbeat", "POST", {"lease": lease(task)})
            if not args.watch:
                return result
            print("Lease renewed", flush=True)
            time.sleep(60)
    raise ValueError("Unknown command")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    sub = parser.add_subparsers(dest="command", required=True)
    for command in ("me", "tasks"):
        child = sub.add_parser(command)
        if command == "tasks":
            child.add_argument("--page", action="store_true", help="Return one cursor page of assigned-task metadata")
            child.add_argument("--limit", type=int, default=100, help="Records per page (1–100)")
            child.add_argument("--cursor", default="", help="next_cursor from the preceding page; use with --page")
    for command in ("claim", "context", "evidence", "release", "heartbeat", "checkpoint", "report"):
        child = sub.add_parser(command)
        child.add_argument("task", help="Opaque ALT task ID returned by JARVIS")
        if command == "heartbeat":
            child.add_argument("--watch", action="store_true", help="Renew every minute until stopped")
        if command in ("checkpoint", "report"):
            child.add_argument("--file", required=True, help="JSON progress document")
            child.add_argument("--key", required=True, help="Stable key; reuse it when retrying identical progress")
    try:
        result = execute(parser.parse_args())
        print(json.dumps(result if result is not None else {"status": "ok"}, indent=2, ensure_ascii=False))
    except (ValueError, OSError, KeyError) as error:
        print(str(error), file=sys.stderr)
        return 1
    except KeyboardInterrupt:
        print("Detached. The saved task remains in JARVIS; no cancellation was sent.", file=sys.stderr)
    return 0


if __name__ == "__main__":
    sys.exit(main())
