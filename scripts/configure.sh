#!/bin/sh
set -eu

umask 077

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

if [ ! -e .env ]; then
	cat > .env <<EOF
POSTGRES_PASSWORD=$(random_hex)
JARVIS_DB_PASSWORD=$(random_hex)
JARVIS_API_TOKEN=$(random_hex)
JARVIS_DISABLE_BOOTSTRAP_TOKEN=false
OPENAI_API_KEY=
OPENAI_MODEL=gpt-4.1
JARVIS_API_URL=http://127.0.0.1:8080
TEMPORAL_BIND_ADDRESS=127.0.0.1
EOF
	chmod 600 .env
	echo "Created .env with local credentials."
else
	echo ".env already exists; left unchanged."
fi

mkdir -p .paro
chmod 700 .paro
if [ ! -e .paro/vault.key ]; then
	random_base64 > .paro/vault.key
	printf '\n' >> .paro/vault.key
	chmod 600 .paro/vault.key
	echo "Created .paro/vault.key for encrypted provider credentials."
else
	echo ".paro/vault.key already exists; left unchanged."
fi
