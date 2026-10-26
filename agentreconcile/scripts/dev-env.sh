#!/usr/bin/env bash
# Generates .env with random local credentials. The API stores only SHA-256
# hashes of service tokens; the raw tokens stay in this file for local use.
set -euo pipefail
target="${1:-.env}"
if [[ -e "$target" ]]; then
  echo "$target already exists; remove it to regenerate credentials" >&2
  exit 1
fi
random() { openssl rand -hex 32; }
sha() { if command -v sha256sum >/dev/null; then printf %s "$1" | sha256sum | cut -d' ' -f1; else printf %s "$1" | shasum -a 256 | cut -d' ' -f1; fi; }
agent="$(random)"; operator="$(random)"
umask 077
cat > "$target" <<ENV
AR_POSTGRES_PASSWORD=$(random)
AR_TICKET_TOKEN=$(random)
# Agent credential: register and read operations.
AR_API_TOKEN=$agent
# Operator credential: read, approve recovery actions, scrape metrics.
AR_OPERATOR_TOKEN=$operator
AR_CREDENTIALS_JSON='[{"tenant_id":"demo","name":"demo-agent","token_sha256":"$(sha "$agent")","scopes":["read","write"]},{"tenant_id":"demo","name":"demo-operator","token_sha256":"$(sha "$operator")","scopes":["read","approve","metrics"]}]'
AR_API_URL=http://127.0.0.1:8091
AR_TICKET_URL=http://127.0.0.1:8092
ENV
echo "wrote $target (mode 600)"
