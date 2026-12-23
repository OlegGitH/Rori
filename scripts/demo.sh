#!/bin/sh
# Keyless demo with a simulated model. usage: scripts/demo.sh start|stop
set -eu

root=$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)
cd "$root"
port=${RORI_DEMO_PORT:-3080}
project=rori-demo

command -v docker >/dev/null 2>&1 || {
	echo "Docker is required but was not found. Install it from https://docs.docker.com/get-docker/" >&2
	exit 1
}
docker info >/dev/null 2>&1 || {
	echo "Docker is installed, but its daemon does not answer. Start Docker and run this command again." >&2
	exit 1
}

# Exported settings take precedence over the demo's own file. Drop them, so that
# neither a real provider key nor another installation's settings get in.
for name in $(env | sed -n 's/^\([A-Z][A-Z0-9_]*\)=.*/\1/p'); do
	case "$name" in
		RORI_* | POSTGRES_* | TEMPORAL_* | MISSION_CONTROL_* | HF_TOKEN | *_API_KEY | *_BASE_URL | COMPOSE_FILE | COMPOSE_PROFILES | COMPOSE_PROJECT_NAME) unset "$name" ;;
	esac
done

compose() {
	RORI_CONSOLE_PORT=$port docker compose --project-name "$project" --env-file .demo/.env -f compose.yaml -f compose.demo.yaml "$@"
}

case "${1:-start}" in
	start) ;;
	stop)
		if [ -f .demo/.env ]; then
			compose down --volumes --remove-orphans
			rm -rf .demo
		fi
		echo "The demo and its data are removed."
		exit 0
		;;
	*)
		echo "usage: $0 start|stop" >&2
		exit 2
		;;
esac

./scripts/configure.sh .demo
compose config --quiet || {
	echo "The demo needs Docker Compose 2.24.4 or newer; this is $(docker compose version --short)." >&2
	exit 1
}

echo "Starting the demo with a SIMULATED model. The first build can take several minutes..."
compose up --detach --build --wait || {
	compose ps --all >&2 || true
	cat >&2 <<MESSAGE

The demo did not start. If port $port is taken, choose another one:
  RORI_DEMO_PORT=3081 make demo
Otherwise read the logs:
  docker compose --project-name $project logs
MESSAGE
	exit 1
}

token=$(sed -n 's/^RORI_API_TOKEN=//p' .demo/.env)
echo
compose exec -T -e "RORI_API_TOKEN=$token" console node --input-type=module - < scripts/demo-mission.mjs

cat <<MESSAGE

Look around:  http://127.0.0.1:$port/login
Login token:  $token

The model is simulated: its answers are canned and say nothing about the quality
of a real model. Remove the demo and its data with: make demo-stop
MESSAGE
