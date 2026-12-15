#!/usr/bin/env bash
SCRIPT_DIR=$(cd "$(dirname "$0")" && pwd)
source "$SCRIPT_DIR/common.sh"

if ! command -v sqlite3 >/dev/null || ! command -v python3 >/dev/null; then
	apt_update
	apt_install sqlite3 python3
fi

db_user=${SUDO_USER:-root}
db_group=$(id -gn "$db_user")
for file in "$SCRIPT_DIR/native.db" "$SCRIPT_DIR/container.db"; do
	if [[ -L $file || ( -e $file && ! -f $file ) ]]; then
		printf 'SQLite path is not a regular file: %s\n' "$file" >&2
		exit 1
	fi
	if [[ ! -e $file ]]; then
		install -o "$db_user" -g "$db_group" -m 660 /dev/null "$file"
	fi
done

bash "$SCRIPT_DIR/docker.sh"
export LOCAL_UID=${SUDO_UID:-$(id -u)}
export LOCAL_GID=${SUDO_GID:-$(id -g)}
docker compose --env-file "$SCRIPT_DIR/.env" -f "$SCRIPT_DIR/compose.yaml" up -d --build --wait
log 'SQLite container and files are ready'
