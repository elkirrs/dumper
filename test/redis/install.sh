#!/usr/bin/env bash
SCRIPT_DIR=$(cd "$(dirname "$0")" && pwd)
source "$SCRIPT_DIR/common.sh"

if [[ ! ${DB_PASS:-} =~ ^[a-zA-Z0-9_]+$ || -z ${DB_PORT:-} ]]; then
	echo 'DB_PASS must contain only letters, digits or underscores, and DB_PORT must not be empty' >&2
	exit 1
fi

if ! installed redis-server; then
	apt_update
	apt_install redis-server redis-tools
	printf '\nrequirepass %s\n' "$DB_PASS" >> /etc/redis/redis.conf
	systemctl restart redis-server
else
	systemctl enable --now redis-server
fi
result=$(REDISCLI_AUTH="$DB_PASS" redis-cli --raw -h 127.0.0.1 -p "$DB_PORT" ping 2>&1) || {
	printf 'Cannot connect to Redis on port %s: %s\n' "$DB_PORT" "$result" >&2
	exit 1
}
if [[ $result != PONG ]]; then
	printf 'Redis authentication failed on port %s; configure its password to match DB_PASS.\n' "$DB_PORT" >&2
	exit 1
fi
log 'Redis is ready'

bash "$SCRIPT_DIR/docker.sh"
log 'starting Redis container'
docker compose --env-file "$SCRIPT_DIR/.env" -f "$SCRIPT_DIR/compose.yaml" up -d --wait
log 'Redis container is ready'
