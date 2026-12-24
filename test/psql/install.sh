#!/usr/bin/env bash
SCRIPT_DIR=$(cd "$(dirname "$0")" && pwd)
source "$SCRIPT_DIR/common.sh"

if ! installed postgresql; then
	apt_update
	apt_install postgresql postgresql-client
fi
systemctl enable --now postgresql

log 'ensuring role myuser and database mydb'
runuser -u postgres -- psql -tAc "SELECT 1 FROM pg_roles WHERE rolname='myuser'" | grep -qx 1 \
	|| runuser -u postgres -- psql -qc "CREATE ROLE myuser LOGIN PASSWORD '$DB_PASS'"
runuser -u postgres -- psql -tAc "SELECT 1 FROM pg_database WHERE datname='mydb'" | grep -qx 1 \
	|| runuser -u postgres -- createdb -O myuser mydb
log "PostgreSQL $(runuser -u postgres -- psql -tAc 'SHOW server_version') is ready"

bash "$SCRIPT_DIR/docker.sh"
log 'starting PostgreSQL container'
if ! docker compose --env-file "$SCRIPT_DIR/.env" -f "$SCRIPT_DIR/compose.yaml" up -d --wait; then
	if ! docker compose --env-file "$SCRIPT_DIR/.env" -f "$SCRIPT_DIR/compose.yaml" logs --no-color --tail 100 postgres >&2; then
		echo 'Failed to read PostgreSQL container logs' >&2
	fi
	exit 1
fi
log 'PostgreSQL container is ready'
