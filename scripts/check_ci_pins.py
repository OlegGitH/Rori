#!/usr/bin/env python3
"""Verify immutable workflow dependencies against the reviewed pin inventory."""
import argparse
import json
from pathlib import Path
import re


def check(root):
    pins = json.loads((root / "scripts/ci-tool-pins.json").read_text())
    expected = {item["action"]: item["commit"] for item in pins["actions"]}
    errors = []
    workflows = sorted(path for path in (root / ".github/workflows").iterdir() if path.suffix in (".yml", ".yaml"))
    for path in workflows:
        name, text = path.name, path.read_text()
        for action, revision in re.findall(r"uses:\s*(?!\./)([^@\s]+)@?([^\s#]*)", text):
            if not re.fullmatch(r"[a-f0-9]{40}", revision):
                errors.append(name + ": mutable dependency " + action)
            elif action not in expected:
                errors.append(name + ": dependency absent from reviewed inventory " + action)
            elif revision != expected[action]:
                errors.append(name + ": dependency differs from reviewed pin " + action)
        if "@latest" in text:
            errors.append(name + ": unversioned tool dependency")
    security = (root / ".github/workflows/security.yml").read_text()
    for tool in pins["go_tools"]:
        if tool["module"] + "/cmd/" not in security or "@" + tool["version"] not in security:
            errors.append("security.yml: missing reviewed Go scanner version")
    return errors


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--root", default=Path.cwd(), type=Path)
    args = parser.parse_args()
    errors = check(args.root)
    for error in errors:
        print(error)
    if errors:
        parser.exit(1, "Workflow dependency gate failed\n")
    print("Workflow action commits and scanner versions match the reviewed inventory.")


if __name__ == "__main__":
    main()
