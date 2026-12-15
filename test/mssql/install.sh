#!/usr/bin/env bash
SCRIPT_DIR=$(cd "$(dirname "$0")" && pwd)
source "$SCRIPT_DIR/common.sh"

if [[ ${ACCEPT_EULA:-} != Y ]]; then
	echo 'Read the Microsoft SQL Server license and set ACCEPT_EULA=Y in test/mssql/.env to proceed' >&2
	exit 1
fi
if [[ ! ${DB_NAME:-} =~ ^[a-zA-Z0-9_]{1,128}$ || ${DB_USER:-} != sa || -z ${DB_PASS:-} || -z ${DB_PORT:-} || -z ${DB_DOCKER_PORT:-} ]]; then
	echo 'DB_NAME must contain only letters, digits or underscores; DB_USER must be sa; password and ports are required' >&2
	exit 1
fi
if [[ $(dpkg --print-architecture) != amd64 ]]; then
	echo 'SQL Server requires an amd64 Ubuntu machine' >&2
	exit 1
fi
if ! command -v curl >/dev/null || ! command -v gpg >/dev/null; then
	apt_update
	apt_install curl ca-certificates gnupg
fi

if ! installed mssql-server; then
	apt_repo mssql-server https://packages.microsoft.com/keys/microsoft.asc \
		"https://packages.microsoft.com/ubuntu/$(os_version)/mssql-server-2022 $(os_codename) main"
	apt_update
	apt_install mssql-server
	log 'configuring SQL Server Developer edition'
	MSSQL_SA_PASSWORD="$DB_PASS" MSSQL_PID=Developer ACCEPT_EULA=Y /opt/mssql/bin/mssql-conf -n setup
fi
systemctl enable --now mssql-server

if ! installed mssql-tools18; then
	apt_repo microsoft-prod https://packages.microsoft.com/keys/microsoft.asc \
		"https://packages.microsoft.com/ubuntu/$(os_version)/prod $(os_codename) main"
	apt_update
	ACCEPT_EULA=Y apt_install mssql-tools18 unixodbc-dev
fi
if [[ ! -x /opt/sqlpackage/sqlpackage ]]; then
	echo 'Install sqlpackage at /opt/sqlpackage/sqlpackage before running the MSSQL scenarios' >&2
	exit 1
fi

backup_dir=/tmp/dumper-mssql-backups
if [[ -L $backup_dir || ( -e $backup_dir && ! -d $backup_dir ) ]]; then
	echo "Backup path is not a real directory: $backup_dir" >&2
	exit 1
fi
if [[ ! -d $backup_dir ]]; then
	if ! command -v setfacl >/dev/null; then
		apt_update
		apt_install acl
	fi
	install -d -o mssql -g mssql -m 770 "$backup_dir"
	setfacl -m "u:10001:rwx,u:${SUDO_USER:-root}:rwx,m::rwx" "$backup_dir"
	setfacl -m "d:u:10001:rwx,d:u:${SUDO_USER:-root}:rwx,d:g:mssql:rwx,d:m::rwx" "$backup_dir"
fi
if ! runuser -u mssql -- test -w "$backup_dir" || ! runuser -u "${SUDO_USER:-root}" -- test -w "$backup_dir"; then
	echo "SQL Server and the SSH user must be able to write to $backup_dir" >&2
	exit 1
fi

export SQLCMDPASSWORD=$DB_PASS
wait_for /opt/mssql-tools18/bin/sqlcmd -S "127.0.0.1,$DB_PORT" -C -U "$DB_USER" -Q 'SELECT 1' -b
log 'starting SQL Server container'
bash "$SCRIPT_DIR/docker.sh"
docker compose --env-file "$SCRIPT_DIR/.env" -f "$SCRIPT_DIR/compose.yaml" up -d --wait
for port in "$DB_PORT" "$DB_DOCKER_PORT"; do
	/opt/mssql-tools18/bin/sqlcmd -S "127.0.0.1,$port" -C -U "$DB_USER" -b \
		-Q "IF DB_ID(N'$DB_NAME') IS NULL CREATE DATABASE [$DB_NAME]"
done
log 'SQL Server databases are ready'
