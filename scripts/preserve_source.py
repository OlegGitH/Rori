#!/usr/bin/env python3
"""Create a secret-scanned local preservation ref without changing HEAD/index.

This is an unreviewed backup, never a release or an off-host copy. Findings stay
private. The scanner executable and policy are explicit, not read from env vars.
"""
import argparse
import datetime
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile


class PreservationError(ValueError):
    pass


def git(root, *args, **kwargs):
    return subprocess.run(["git", *args], cwd=str(root), check=True,
                          stdout=subprocess.PIPE, stderr=subprocess.PIPE, **kwargs).stdout


def excluded_path(path):
    parts = Path(path).parts
    name = parts[-1]
    sample = name == ".env.example" or (name.startswith(".env.") and name.endswith(".example"))
    return (any(p in (".paro", ".backup", "node_modules", "coverage", ".terraform", "__pycache__")
                or p.startswith(".next") for p in parts[:-1])
            or ((name == ".env" or name.startswith(".env.")) and not sample)
            or name.endswith((".tfstate", ".tfstate.backup", ".p12", ".pfx", ".key", ".pem")))


def snapshot(root, destination, scanner, policy, reference, scan_only=False):
    root = root.resolve()
    destination = destination.resolve()
    if destination.exists():
        raise PreservationError("Use a new preservation directory; existing backups are never overwritten")
    if not scanner.is_file() or not os.access(str(scanner), os.X_OK) or not policy.is_file():
        raise PreservationError("An executable scanner and explicit policy file are required")
    git(root, "check-ref-format", reference)
    if not reference.startswith("refs/heads/preservation/"):
        raise PreservationError("Only a preservation branch may be created")
    if subprocess.run(["git", "show-ref", "--verify", "--quiet", reference], cwd=str(root)).returncode == 0:
        raise PreservationError("Preservation reference already exists")
    destination.mkdir(parents=True, mode=0o700)
    destination.chmod(0o700)
    head = git(root, "rev-parse", "HEAD").decode().strip()
    index_digest = hashlib.sha256(git(root, "ls-files", "--stage", "-z")).hexdigest()
    with tempfile.TemporaryDirectory(prefix=".stage-", dir=str(destination)) as temporary:
        temporary = Path(temporary)
        index = temporary / "index"
        env = dict(os.environ, GIT_INDEX_FILE=str(index))
        for key in ("GITLEAKS_CONFIG", "GITLEAKS_CONFIG_TOML"):
            env.pop(key, None)
        git(root, "read-tree", head, env=env)
        git(root, "add", "-A", "--", ".", env=env)
        entries = git(root, "ls-files", "--stage", "-z", env=env).decode().split("\0")
        files = []
        for entry in filter(None, entries):
            metadata, path = entry.split("\t", 1)
            mode = metadata.split()[0]
            if excluded_path(path):
                raise PreservationError("A private/generated path is tracked; remove it from the backup selection first: " + path)
            if mode not in ("100644", "100755"):
                raise PreservationError("Symlinks/submodules need a separate reviewed preservation contract: " + path)
            files.append(path)
        tree = git(root, "write-tree", env=env).decode().strip()
        stage = temporary / "source"
        stage.mkdir(mode=0o700)
        git(root, "checkout-index", "-a", "--prefix=" + str(stage) + "/", env=env)
        # Ignore comments cannot hide findings; there is no implicit ignore file.
        findings = destination / "findings-private.json"
        log = destination / "scanner-private.log"
        with log.open("w") as stream:
            log.chmod(0o600)
            result = subprocess.run([str(scanner.resolve()), "dir", str(stage), "--config", str(policy.resolve()),
                                     "--gitleaks-ignore-path", str(temporary / "absent.ignore"),
                                     "--ignore-gitleaks-allow", "--redact=100", "--no-banner", "--no-color",
                                     "--report-format=json", "--report-path", str(findings), "--timeout=120"],
                                    env=env, stdout=stream, stderr=subprocess.STDOUT)
        if findings.exists():
            findings.chmod(0o600)
        if result.returncode != 0:
            raise PreservationError("Secret scan did not pass; inspect only the private findings/log. No backup ref was created")
        proof = {"version": 1, "kind": "local-unreviewed-preservation", "source_head": head,
                 "source_tree": tree, "files": len(files), "secret_scan_passed": True,
                 "policy_sha256": hashlib.sha256(policy.read_bytes()).hexdigest(),
                 "scanner_sha256": hashlib.sha256(scanner.read_bytes()).hexdigest(),
                 "off_host_copy": False, "release_certified": False, "reviewed": False}
        if scan_only:
            proof["scan_only"] = True
        else:
            archive = destination / "source.tar"
            with archive.open("wb") as stream:
                archive.chmod(0o600)
                subprocess.run(["git", "archive", "--format=tar", tree], cwd=str(root), check=True, stdout=stream)
            # An orphan commit preserves the scanned tree without exporting
            # unscanned historical secrets. HEAD history stays in the original repo.
            commit = git(root, "-c", "user.name=Rori Preservation", "-c", "user.email=preservation@localhost",
                         "commit-tree", tree, "-m", "Unreviewed local preservation [skip ci]; not a release").decode().strip()
            git(root, "update-ref", reference, commit, "0" * 40)
            try:
                bundle = destination / "source.bundle"
                git(root, "bundle", "create", str(bundle), reference)
                bundle.chmod(0o600)
                git(root, "bundle", "verify", str(bundle))
            except Exception:
                git(root, "update-ref", "-d", reference, commit)
                raise
            proof.update(reference=reference, preservation_commit=commit,
                         history_included=False, bundle_sha256=hashlib.sha256(bundle.read_bytes()).hexdigest(),
                         archive_sha256=hashlib.sha256(archive.read_bytes()).hexdigest())
        if git(root, "rev-parse", "HEAD").decode().strip() != head or hashlib.sha256(git(root, "ls-files", "--stage", "-z")).hexdigest() != index_digest:
            raise PreservationError("HEAD/index changed concurrently; inspect backup before using it")
        proof["head_and_index_unchanged"] = True
        proof["created_at"] = datetime.datetime.now(datetime.timezone.utc).isoformat()
        (destination / "manifest.json").write_text(json.dumps(proof, indent=2) + "\n")
        (destination / "manifest.json").chmod(0o600)
        return proof


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--destination", required=True, type=Path)
    parser.add_argument("--scanner", required=True, type=Path)
    parser.add_argument("--policy", type=Path, default=Path(".gitleaks.toml"))
    parser.add_argument("--ref", required=True)
    parser.add_argument("--scan-only", action="store_true")
    args = parser.parse_args()
    try:
        proof = snapshot(Path.cwd(), args.destination, args.scanner, args.policy, args.ref, args.scan_only)
        print(json.dumps(proof, indent=2))
    except (PreservationError, subprocess.CalledProcessError, OSError) as error:
        parser.exit(1, "Preservation stopped: " + str(error) + "\n")


if __name__ == "__main__":
    main()
