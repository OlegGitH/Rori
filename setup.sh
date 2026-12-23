#!/bin/sh
set -eu

root=$(CDPATH= cd -- "$(dirname "$0")" && pwd)
cd "$root"

remote=false
open_browser=true

usage() {
	cat <<'EOF'
Usage: ./setup.sh [--remote] [--no-open]

  ./setup.sh             Start Rori for this computer.
  ./setup.sh --remote    Also enable private access for other Tailscale computers.

The setup is safe to run again. Existing credentials and database volumes are
preserved. It builds the images from this checkout; with RORI_VERSION set in .env
or the environment it downloads that released version instead.

To try Rori without an API key, run: make demo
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

# setting NAME DEFAULT prints a value as Compose sees it: environment, then .env.
setting() {
	value=$(printenv "$1" || true)
	if [ -z "$value" ] && [ -f .env ]; then
		value=$(sed -n "s/^$1=//p" .env | tail -n 1)
	fi
	printf '%s\n' "${value:-$2}"
}

# free_port SETTING DEFAULT SERVICE stops with advice when another program has the
# port. curl's exit status 7 means that the connection was refused.
free_port() {
	port=$(setting "$1" "$2")
	case "$running" in *" $3 "*) return ;; esac
	status=0
	curl --silent --output /dev/null --max-time 2 "http://127.0.0.1:$port/" || status=$?
	if [ "$status" -ne 7 ]; then
		cat >&2 <<EOF
Port $port, needed by the $3 service, is already used by another program.
Stop that program, or add another port to .env and run ./setup.sh again:
  $1=$((port + 1))
To see what uses it: lsof -nP -iTCP:$port -sTCP:LISTEN
EOF
		exit 1
	fi
}

command -v docker >/dev/null 2>&1 || {
	echo "Docker is required but was not found. Install it from https://docs.docker.com/get-docker/" >&2
	exit 1
}
need curl
docker compose version >/dev/null 2>&1 || {
	echo "Docker Compose v2 is required (the 'docker compose' command). Update Docker, or install the plugin: https://docs.docker.com/compose/install/" >&2
	exit 1
}
docker_error=$(docker info 2>&1 >/dev/null) || {
	case "$docker_error" in
		*"permission denied"*) echo "Docker is running, but this account may not use it. On Linux, see https://docs.docker.com/engine/install/linux-postinstall/" >&2 ;;
		*) echo "Docker is installed, but its daemon does not answer. Start Docker and run this command again." >&2 ;;
	esac
	exit 1
}

./scripts/configure.sh
docker compose config --quiet || {
	echo "The configuration is invalid. Compare .env with .env.example." >&2
	exit 1
}
running=" $(docker compose ps --status running --services 2>/dev/null | tr '\n' ' ') "
free_port RORI_CONSOLE_PORT 3000 console
free_port RORI_API_PORT 8080 api
free_port RORI_TEMPORAL_PORT 7233 temporal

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

start_failed() {
	docker compose ps --all >&2 || true
	echo "Rori did not start. Read the messages above and 'docker compose logs'." >&2
	exit 1
}

version=$(setting RORI_VERSION local)
if [ "$version" = local ]; then
	echo "Building Rori from this checkout. The first build can take several minutes..."
	docker compose up --detach --build || start_failed
else
	echo "Downloading Rori $version..."
	docker compose pull console migrate api worker || {
		cat >&2 <<EOF
The images for RORI_VERSION=$version could not be downloaded. Check that this
version is published at https://github.com/OlegGitH/Rori/releases, or remove
RORI_VERSION from .env to build from this checkout.
EOF
		exit 1
	}
	docker compose up --detach --no-build || start_failed
fi

./scripts/doctor.sh

if [ "$remote" = true ]; then
	./scripts/remote-access.sh on
fi

token=$(awk 'index($0, "RORI_API_TOKEN=") == 1 { sub(/^[^=]*=/, ""); print; exit }' .env)
if [ -z "$token" ]; then
	echo "RORI_API_TOKEN is missing from .env." >&2
	exit 1
fi

bootstrap_disabled=$(awk 'index($0, "RORI_DISABLE_BOOTSTRAP_TOKEN=") == 1 { sub(/^[^=]*=/, ""); print; exit }' .env)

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

login_url="http://127.0.0.1:$(setting RORI_CONSOLE_PORT 3000)/login"
cat <<EOF

Rori is ready.

  Open:        $login_url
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
  1. Add a provider key under Settings -> Credential vault and test it.
  2. Start work under Work -> Runs -> Launch mission.
  3. Optional: connect a computer under Agents -> Computers.

Useful commands:
  make start     start an existing installation
  make status    check every service
  make logs      follow API and worker logs
  make down      stop Rori without deleting data
EOF

if [ "$open_browser" = true ] && [ -t 1 ]; then
	if command -v open >/dev/null 2>&1; then
		open "$login_url" >/dev/null 2>&1 || true
	elif command -v xdg-open >/dev/null 2>&1; then
		xdg-open "$login_url" >/dev/null 2>&1 || true
	fi
fi
