#!/usr/bin/env python3
"""Refuse a container verification run before it exhausts the developer disk."""
import argparse
import shutil
from pathlib import Path


def require_capacity(path, minimum_gib):
    free = shutil.disk_usage(path).free
    if free < minimum_gib * 1024 ** 3:
        raise ValueError("Container verification needs at least {} GiB free; only {:.2f} GiB is available. Use an isolated runner or free generated caches first. No stack was started.".format(minimum_gib, free / 1024 ** 3))
    return free


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--path", type=Path, default=Path.cwd())
    parser.add_argument("--min-free-gib", type=int, default=20)
    args = parser.parse_args()
    if args.min_free_gib < 1:
        parser.error("minimum free space must be positive")
    try:
        free = require_capacity(args.path, args.min_free_gib)
    except (OSError, ValueError) as error:
        parser.exit(2, str(error) + "\n")
    print("Verification capacity checked: {:.2f} GiB free.".format(free / 1024 ** 3))


if __name__ == "__main__":
    main()
