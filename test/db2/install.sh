#!/usr/bin/env bash
SCRIPT_DIR=$(cd "$(dirname "$0")" && pwd)
source "$SCRIPT_DIR/common.sh"

if [[ ${LICENSE:-} != accept ]]; then
	echo 'Read the IBM Db2 license and set LICENSE=accept in test/db2/.env to proceed' >&2
	exit 1
fi
if [[ ! ${DB_NAME:-} =~ ^[A-Z][A-Z0-9_]{0,7}$ || ${DB_USER:-} != db2inst1 || -z ${DB_PASS:-} ]]; then
	echo 'DB_NAME must be an uppercase Db2 database name of at most 8 characters; DB_USER must be db2inst1; DB_PASS is required' >&2
	exit 1
fi
if [[ ! -r /home/db2inst1/sqllib/db2profile ]]; then
	echo 'Install and configure a native Db2 instance at /home/db2inst1 first' >&2
	exit 1
fi
for dir in /tmp/dumper-db2-native /tmp/dumper-db2-container; do
	if [[ -L $dir || ! -d $dir ]]; then
		printf 'Create a real directory with Db2 and SSH-user access: %s\n' "$dir" >&2
		exit 1
	fi
done
if ! bash "$SCRIPT_DIR/db2-native.sh" list db directory | grep -Fq -- "$DB_NAME"; then
	printf 'Native Db2 database %s is not catalogued or is inaccessible\n' "$DB_NAME" >&2
	exit 1
fi

bash "$SCRIPT_DIR/docker.sh"
docker compose --env-file "$SCRIPT_DIR/.env" -f "$SCRIPT_DIR/compose.yaml" up -d --wait
log 'Db2 instances are ready'
