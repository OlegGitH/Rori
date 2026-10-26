#!/bin/sh
set -eu

root=$(CDPATH= cd -- "$(dirname "$0")" && pwd)
cd "$root"

remote=false
open_browser=true

usage() {
	cat <<'EOF'
Usage: ./setup.sh [--remote] [--no-open]

  ./setup.sh             Start JARVIS for this computer.
  ./setup.sh --remote    Also enable private access for other Tailscale computers.

The setup is safe to run again. Existing credentials and database volumes are
preserved.
EOF
}

while [ "$#" -gt 0 ]; do
	case "$1" in
		--remote) remote=true ;;
		--no-open) open_browser=false ;;
		-h|--help) usage; exit 0 ;;
		*) echo "Unknown option: $1" >&2; usage >&2; exit 2 ;;
	esac
	shift
done

need() {
	if ! command -v "$1" >/dev/null 2>&1; then
		echo "$1 is required but was not found." >&2
		exit 1
	fi
}

tailscale_command() {
	if command -v tailscale >/dev/null 2>&1; then
		command -v tailscale
	elif [ -x /Applications/Tailscale.app/Contents/MacOS/Tailscale ]; then
		printf '%s\n' /Applications/Tailscale.app/Contents/MacOS/Tailscale
	else
		return 1
	fi
}

need docker
need curl
docker compose version >/dev/null 2>&1 || {
	echo "Docker Compose is required. Install or update Docker Desktop." >&2
	exit 1
}
docker info >/dev/null 2>&1 || {
	echo "Docker is installed, but its daemon is not running. Start Docker Desktop and run this command again." >&2
	exit 1
}

./scripts/configure.sh

if [ "$remote" = true ]; then
	if ! tailscale_bin=$(tailscale_command); then
		cat >&2 <<'EOF'
Remote setup requires Tailscale. Install it on both computers, sign in to the
same tailnet, and run ./setup.sh --remote again.
EOF
		exit 1
	fi
	"$tailscale_bin" status >/dev/null 2>&1 || {
		echo "Tailscale is installed but is not connected. Sign in and try again." >&2
		exit 1
	}
	echo "Remote agents will use the private HTTPS console connection."
fi

echo "Starting JARVIS. The first build can take several minutes..."
docker compose up -d --build

./scripts/doctor.sh

if [ "$remote" = true ]; then
	./scripts/remote-access.sh on
fi

token=$(awk 'index($0, "JARVIS_API_TOKEN=") == 1 { sub(/^[^=]*=/, ""); print; exit }' .env)
if [ -z "$token" ]; then
	echo "JARVIS_API_TOKEN is missing from .env." >&2
	exit 1
fi

bootstrap_disabled=$(awk 'index($0, "JARVIS_DISABLE_BOOTSTRAP_TOKEN=") == 1 { sub(/^[^=]*=/, ""); print; exit }' .env)

copied=false
if [ "$bootstrap_disabled" != true ]; then
	if command -v pbcopy >/dev/null 2>&1; then
		printf %s "$token" | pbcopy
		copied=true
	elif command -v wl-copy >/dev/null 2>&1; then
		printf %s "$token" | wl-copy
		copied=true
	fi
fi

cat <<'EOF'

JARVIS is ready.

  Open:        http://127.0.0.1:3000/login
  Radar:       http://127.0.0.1:3100/login
EOF
if [ "$bootstrap_disabled" = true ]; then
	echo "  Login:       use an existing personal token (bootstrap token is disabled)"
else
	echo "  Login token: $token"
	if [ "$copied" = true ]; then
		echo "  Clipboard:   login token copied"
	fi
fi

cat <<'EOF'

After signing in:
  1. Add a model key under System -> Credential Vault.
  2. Open Control -> Computer Agents to connect another computer.

Useful commands:
  make start     start an existing installation
  make status    check every service
  make logs      follow API and worker logs
  make down      stop JARVIS without deleting data
EOF

if [ "$open_browser" = true ] && [ -t 1 ]; then
	if command -v open >/dev/null 2>&1; then
		open http://127.0.0.1:3000/login >/dev/null 2>&1 || true
	elif command -v xdg-open >/dev/null 2>&1; then
		xdg-open http://127.0.0.1:3000/login >/dev/null 2>&1 || true
	fi
fi
