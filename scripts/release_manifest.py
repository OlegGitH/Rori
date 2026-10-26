#!/usr/bin/env python3
"""Create a source-only release manifest. Never accepts a dirty release tree."""
import argparse
import hashlib
import json
from pathlib import Path
import subprocess

def manifest(root):
    def git(*args):
        return subprocess.run(['git', *args], cwd=root, check=True, stdout=subprocess.PIPE, stderr=subprocess.PIPE).stdout
    if git('status', '--porcelain', '--untracked-files=normal').strip():
        raise ValueError('Release source is dirty; review and commit the intended change set first. No source was committed automatically.')
    files = sorted((root/'internal/state/migrations').glob('*.sql'))
    if not files:
        raise ValueError('No embedded migration set found')
    return {'version': 1, 'source_revision': git('rev-parse', 'HEAD').decode().strip(), 'source_tree': git('rev-parse', 'HEAD^{tree}').decode().strip(), 'schema_version': max(int(p.name.split('_')[0]) for p in files), 'migrations': [{'file': str(p.relative_to(root)), 'sha256': hashlib.sha256(p.read_bytes()).hexdigest()} for p in files], 'release_certified': False, 'remaining_evidence': ['signed image digests and SBOMs', 'exact-revision complete test and security workflows', 'approved configuration/secret versions', 'deployed identity, recovery, load and security acceptance']}

def main():
    parser=argparse.ArgumentParser();parser.add_argument('--output',required=True);args=parser.parse_args()
    try:
        result=manifest(Path.cwd());Path(args.output).write_text(json.dumps(result,indent=2)+'\n')
    except (ValueError,subprocess.CalledProcessError) as error:
        parser.exit(1,str(error)+'\n')
if __name__=='__main__':main()
