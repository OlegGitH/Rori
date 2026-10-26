#!/usr/bin/env python3
"""Persist non-secret project app connections from authenticated Rori records."""
import argparse
import json
import os
from pathlib import Path
import re
import tempfile
from urllib.parse import urlsplit
from urllib.request import Request, build_opener, HTTPRedirectHandler

ROOT = Path(__file__).resolve().parents[1]
APPS = {
    "plugins": ("plugin-studio", "PLUGIN_PROJECT_ID", "Agent Plugin Studio"),
    "investment": ("investment-lab", "INVESTMENT_PROJECT_ID", "Investment Idea Lab"),
    "radar": ("radar", "RADAR_PROJECT_ID", "World Future Radar"),
    "income": ("income-manager", "INCOME_PROJECT_ID", "IncomeManager"),
    "science": ("scientist-lab", "SCIENCE_PROJECT_ID", "Citizen Scientist Lab"),
    "mobile": ("mobile-studio", "STUDIO_PROJECT_ID", "Mobile App Studio"),
}


def origin(value):
    url = urlsplit(value)
    if url.username or url.password or url.query or url.fragment or url.path not in ("", "/"):
        raise ValueError("Use an origin without credentials, path, query or fragment")
    if not url.hostname or (url.scheme != "https" and not (url.scheme == "http" and url.hostname in ("localhost", "127.0.0.1", "::1"))):
        raise ValueError("Remote origins require HTTPS; local HTTP is loopback only")
    _ = url.port  # Reject malformed ports before sending an authorization header.
    return "{}://{}".format(url.scheme, url.netloc)


def choose_project(rows, title, project_id=None):
    matches = [row for row in rows if row.get("status") == "active" and
               (row.get("id") == project_id if project_id else row.get("title") == title)]
    if len(matches) != 1 or not re.fullmatch(r"[A-Za-z0-9_-]{1,128}", str(matches[0].get("id", ""))):
        raise ValueError("Expected one active project; use --project-id to resolve ambiguity")
    return matches[0]


def merge_settings(text, values):
    # Keep unrelated local settings private and intact, including comments.
    lines = [line for line in text.splitlines() if line.split("=", 1)[0].strip() not in values]
    for key, value in values.items():
        if "\n" in value or "\r" in value:
            raise ValueError("Configuration values must be single-line")
        lines.append(key + "=" + value)
    return "\n".join(lines) + "\n"


def save_settings(destination, values):
    if destination.is_symlink():
        raise ValueError("Refusing a symlinked configuration file")
    text = destination.read_text() if destination.exists() else ""
    merged = merge_settings(text, values)
    temporary = None
    try:
        with tempfile.NamedTemporaryFile(mode="w", dir=str(destination.parent), delete=False) as handle:
            temporary = handle.name
            os.chmod(temporary, 0o600)
            handle.write(merged)
        os.replace(temporary, str(destination))
    finally:
        if temporary and os.path.exists(temporary):
            os.unlink(temporary)


class NoRedirect(HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--app", choices=sorted(APPS), required=True)
    parser.add_argument("--project-id")
    parser.add_argument("--api", default="http://127.0.0.1:8080")
    parser.add_argument("--control", default="http://127.0.0.1:3000")
    parser.add_argument("--apply", action="store_true", help="Write .env.local; default is a preview")
    args = parser.parse_args()
    try:
        api, control = origin(args.api), origin(args.control)
        token = os.environ.get("JARVIS_API_TOKEN", "")
        if not token:
            for line in (ROOT / ".env").read_text().splitlines():
                if line.startswith("JARVIS_API_TOKEN="):
                    token = line.split("=", 1)[1].strip().strip("\"'")
        if not token:
            raise ValueError("Configure the owner token in the environment or root .env")
        rows = []
        opener = build_opener(NoRedirect())
        for offset in range(0, 1000, 100):
            request = Request(api + "/v1/projects?limit=100&offset=" + str(offset), headers={"Authorization": "Bearer " + token, "Accept": "application/json"})
            with opener.open(request, timeout=10) as response:
                page = json.loads(response.read(2 * 1024 * 1024))
            if not isinstance(page, list):
                raise ValueError("Unexpected project response")
            rows.extend(page)
            if len(page) < 100:
                break
        directory, key, title = APPS[args.app]
        project = choose_project(rows, title, args.project_id)
        values = {key: project["id"], "JARVIS_API_URL": api, "JARVIS_CONTROL_URL": control}
        destination = ROOT / "web" / directory / ".env.local"
        if args.apply:
            save_settings(destination, values)
        print(json.dumps({"app": args.app, "project_id": project["id"], "written": args.apply, "file": str(destination.relative_to(ROOT)), "keys": sorted(values)}))
    except Exception:
        # Do not echo HTTP bodies, environment values or credentials on failures.
        parser.exit(1, "Configuration failed. Check the API, identity, active project and origin arguments. No credentials are printed.\n")


if __name__ == "__main__":
    main()
