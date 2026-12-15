#!/usr/bin/env bash
SCRIPT_DIR=$(cd "$(dirname "$0")" && pwd)
source "$SCRIPT_DIR/common.sh"

if [[ ! ${DB_NAME:-} =~ ^[a-zA-Z0-9_]{1,64}$ || ! ${DB_USER:-} =~ ^[a-zA-Z0-9_]{1,32}$ || -z ${DB_PASS:-} ]]; then
	echo 'DB_NAME and DB_USER must contain only letters, digits or underscores, and DB_PASS must not be empty' >&2
	exit 1
fi
if installed mysql-server; then
	echo 'mysql-server conflicts with mariadb-server; use a separate machine' >&2
	exit 1
fi
if ! installed mariadb-server; then
	apt_update
	apt_install mariadb-server mariadb-client
fi
systemctl enable --now mariadb

actual_port=$(mariadb -Nse 'SELECT @@port')
if [[ $actual_port != "${DB_PORT:-}" ]]; then
	printf 'MariaDB port is %s, but DB_PORT is %s\n' "$actual_port" "${DB_PORT:-unset}" >&2
	exit 1
fi

log "ensuring MariaDB user $DB_USER and database $DB_NAME"
escaped_password=${DB_PASS//\'/\'\'}
mariadb <<SQL
SET SESSION sql_mode = CONCAT(@@sql_mode, ',NO_BACKSLASH_ESCAPES');
CREATE DATABASE IF NOT EXISTS \`$DB_NAME\`;
CREATE USER IF NOT EXISTS '$DB_USER'@'%' IDENTIFIED BY '$escaped_password';
GRANT ALL PRIVILEGES ON \`$DB_NAME\`.* TO '$DB_USER'@'%';
SQL
log "MariaDB $(mariadb -Nse 'SELECT VERSION()') is ready"

bash "$SCRIPT_DIR/docker.sh"
log 'starting MariaDB container'
docker compose --env-file "$SCRIPT_DIR/.env" -f "$SCRIPT_DIR/compose.yaml" up -d --wait
log 'MariaDB container is ready'
