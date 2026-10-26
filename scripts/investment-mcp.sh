#!/usr/bin/env bash
# Dedicated market-data-only MCP process. Never source the application's .env.
set -euo pipefail
if [[ -z ${ALPACA_API_KEY:-} || -z ${ALPACA_SECRET_KEY:-} ]]; then
  echo 'Set ALPACA_API_KEY and ALPACA_SECRET_KEY in the MCP process secret environment.' >&2
  exit 2
fi
if ! command -v uvx >/dev/null 2>&1; then
  echo 'Install uv/uvx: https://docs.astral.sh/uv/getting-started/installation/' >&2
  exit 2
fi
# Do not accept caller-supplied groups: account includes update_account_config,
# trading includes liquidation, and watchlists includes mutations.
exec env -i PATH="$PATH" HOME="${HOME:-/tmp}" \
  ALPACA_API_KEY="$ALPACA_API_KEY" ALPACA_SECRET_KEY="$ALPACA_SECRET_KEY" \
  ALPACA_TOOLSETS=stock-data,news ALPACA_PAPER_TRADE=true \
  uvx --from alpaca-mcp-server==2.3.2 alpaca-mcp-server
