#!/bin/sh
# Creates .env and .paro/vault.key with random local credentials. Existing files
# are never overwritten. usage: scripts/configure.sh [DIRECTORY]
set -eu

umask 077
root=$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)
directory=${1:-$root}
mkdir -p "$directory"
cd "$directory"

random_hex() {
	if command -v openssl >/dev/null 2>&1; then
		openssl rand -hex 32
	else
		od -An -N32 -tx1 /dev/urandom | tr -d ' \n'
	fi
}

random_base64() {
	if command -v openssl >/dev/null 2>&1; then
		openssl rand -base64 32 | tr -d '\n'
	else
		dd if=/dev/urandom bs=32 count=1 2>/dev/null | base64 | tr -d '\n'
	fi
}

# The API and worker run as the owner of the vault key. The administrator's key
# is given to the image's unprivileged user instead of running them as root.
uid=$(id -u)
gid=$(id -g)
if [ "$uid" -eq 0 ]; then
	uid=65532
	gid=65532
fi

if [ ! -e .env ]; then
	cat > .env <<ENV
# Local credentials. .env.example lists the optional settings; defaults,
# including the model routes, are in compose.yaml.
POSTGRES_PASSWORD=$(random_hex)
RORI_DB_PASSWORD=$(random_hex)
RORI_API_TOKEN=$(random_hex)
RORI_DISABLE_BOOTSTRAP_TOKEN=false
RORI_UID=$uid
RORI_GID=$gid
OPENAI_API_KEY=
RORI_API_URL=http://127.0.0.1:8080
ENV
	echo "Created .env with local credentials."
elif [ "$(uname -s)" = Linux ] && ! grep -q '^RORI_UID=' .env; then
	# Installations from before this setting could not read the key on Linux
	# unless its owner had been changed; keep whichever owner it has now.
	if [ -e .paro/vault.key ]; then
		uid=$(stat -c %u .paro/vault.key)
		gid=$(stat -c %g .paro/vault.key)
	fi
	printf '\nRORI_UID=%s\nRORI_GID=%s\n' "$uid" "$gid" >> .env
	echo "Added RORI_UID and RORI_GID to .env so the services can read the vault key."
else
	echo ".env already exists; left unchanged."
fi

mkdir -p .paro
chmod 700 .paro
if [ ! -e .paro/vault.key ]; then
	random_base64 > .paro/vault.key
	printf '\n' >> .paro/vault.key
	chmod 600 .paro/vault.key
	if [ "$(id -u)" -eq 0 ]; then
		chown "$uid:$gid" .paro/vault.key
	fi
	echo "Created .paro/vault.key for encrypted provider credentials."
else
	echo ".paro/vault.key already exists; left unchanged."
fi
