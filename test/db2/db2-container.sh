#!/usr/bin/env bash
set -Eeuo pipefail
SCRIPT_DIR=$(cd "$(dirname "$0")" && pwd)
exec docker compose --env-file "$SCRIPT_DIR/.env" -f "$SCRIPT_DIR/compose.yaml" \
	exec -T --user db2inst1 db2 bash -c \
	'home=$(getent passwd "$(id -un)" | cut -d: -f6); source "$home/sqllib/db2profile"; exec db2 "$@"' -- "$@"
