#!/bin/sh
# Renames legacy JARVIS_ settings to RORI_ in the given env files (default:
# .env and web/.env.local). Values are not read or printed. Each changed file
# keeps a private backup beside it as <file>.jarvis-backup.
set -eu
[ "$#" -gt 0 ] || set -- .env web/.env.local
for file in "$@"; do
	[ -f "$file" ] || continue
	if ! grep -q -E '^(export +)?JARVIS_[A-Z0-9]' "$file"; then
		echo "$file: nothing to rename"
		continue
	fi
	umask 077
	cp -p "$file" "$file.jarvis-backup"
	chmod 600 "$file.jarvis-backup"
	temporary=$(mktemp "$file.XXXXXX")
	sed -E 's/^((export +)?)JARVIS_([A-Z0-9])/\1RORI_\3/; s/\$\{JARVIS_([A-Z0-9])/${RORI_\1/g' "$file.jarvis-backup" > "$temporary"
	chmod 600 "$temporary"
	mv "$temporary" "$file"
	echo "$file: renamed $(grep -c -E '^(export +)?RORI_[A-Z0-9]' "$file") setting(s); backup in $file.jarvis-backup"
done
