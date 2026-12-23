#!/bin/sh
set -eu

action=${1:-status}
cd "$(dirname "$0")/.."
port=$(awk 'index($0, "RORI_CONSOLE_PORT=") == 1 { sub(/^[^=]*=/, ""); value = $0 } END { print value }' .env 2>/dev/null || true)
console_url=${RORI_CONSOLE_URL:-http://127.0.0.1:${port:-3000}}

if command -v tailscale >/dev/null 2>&1; then
  tailscale_bin=$(command -v tailscale)
elif [ -x /Applications/Tailscale.app/Contents/MacOS/Tailscale ]; then
  tailscale_bin=/Applications/Tailscale.app/Contents/MacOS/Tailscale
else
  cat >&2 <<'EOF'
Tailscale is not installed.
Install it on both computers from https://tailscale.com/download and sign in to
the same tailnet, then run `make remote-on` on the Rori host.
EOF
  exit 2
fi

case "$action" in
  on)
    if ! curl --fail --silent --show-error --max-time 3 "$console_url/dashboard" >/dev/null; then
      echo "Rori console is not reachable at $console_url; start it first." >&2
      exit 1
    fi
    "$tailscale_bin" status >/dev/null
    "$tailscale_bin" serve --bg --yes "$console_url"
    echo
    echo "Rori is available only inside your tailnet at:"
    "$tailscale_bin" serve status
    ;;
  off)
    "$tailscale_bin" serve --https=443 off
    echo "Rori tailnet access is disabled. Local access is unchanged."
    ;;
  status)
    "$tailscale_bin" status
    echo
    "$tailscale_bin" serve status
    ;;
  *)
    echo "usage: $0 on|off|status" >&2
    exit 2
    ;;
esac
