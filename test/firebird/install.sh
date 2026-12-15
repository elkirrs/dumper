#!/usr/bin/env bash
SCRIPT_DIR=$(cd "$(dirname "$0")" && pwd)
source "$SCRIPT_DIR/common.sh"

if [[ -z ${DB_USER:-} || -z ${DB_PASS:-} || -z ${DB_PORT:-} || -z ${DB_DOCKER_PORT:-} ]]; then
	echo 'Firebird user, password and both ports are required' >&2
	exit 1
fi
if [[ ! $DB_PORT =~ ^[0-9]{1,5}$ || ! $DB_DOCKER_PORT =~ ^[0-9]{1,5}$ ]]; then
	echo 'DB_PORT and DB_DOCKER_PORT must be numeric ports' >&2
	exit 1
fi
if (( 10#$DB_PORT < 1 || 10#$DB_PORT > 65535 || 10#$DB_DOCKER_PORT < 1 || 10#$DB_DOCKER_PORT > 65535 || 10#$DB_PORT == 10#$DB_DOCKER_PORT )); then
	echo 'DB_PORT and DB_DOCKER_PORT must be different ports between 1 and 65535' >&2
	exit 1
fi
if [[ ${DB_USER^^} != SYSDBA ]]; then
	echo 'This Firebird setup requires DB_USER=SYSDBA, including for the Docker instance' >&2
	exit 1
fi

if ! installed firebird4.0-server; then
	if [[ -d /etc/firebird || -d /opt/firebird ]]; then
		echo 'Existing Firebird installation or configuration found; review it before installing Firebird 4.0' >&2
		exit 1
	fi
	if [[ $DB_PASS == *$'\n'* || $DB_PASS == *$'\r'* || $DB_PASS == *$'\t'* ]]; then
		echo 'DB_PASS must not contain tabs or line breaks for unattended Firebird installation' >&2
		exit 1
	fi
	apt_update
	apt_install debconf-utils
	printf 'firebird4.0-server shared/firebird/sysdba_password/first_install password %s\n' "$DB_PASS" |
		debconf-set-selections
	apt_install firebird4.0-server firebird4.0-utils firebird-utils
	config=/etc/firebird/4.0/firebird.conf
	sed -i -E '/^[[:space:]]*(RemoteBindAddress|RemoteServicePort)[[:space:]]*=/d' "$config"
	printf '\nRemoteBindAddress = 127.0.0.1\nRemoteServicePort = %s\n' "$((10#$DB_PORT))" >> "$config"
	systemctl restart firebird4.0
elif ! command -v isql-fb >/dev/null || ! command -v gbak >/dev/null; then
	apt_update
	apt_install firebird4.0-utils firebird-utils
fi

systemctl enable firebird4.0
systemctl start firebird4.0
export ISC_USER=$DB_USER ISC_PASSWORD=$DB_PASS
database=/var/lib/firebird/data/dumper.fdb
for path in /var/lib/firebird /var/lib/firebird/data "$database"; do
	if [[ -L $path ]]; then
		printf 'Firebird test path must not be a symlink: %s\n' "$path" >&2
		exit 1
	fi
done
if [[ ! -e $database ]]; then
	if [[ ! -d /var/lib/firebird/data ]]; then
		install -d -o firebird -g firebird -m 750 /var/lib/firebird/data
	fi
	log "creating native Firebird database $database"
	printf "CREATE DATABASE '%s';\nQUIT;\n" "$database" |
		runuser -u firebird -- isql-fb -q -bail
fi

wait_for_firebird() {
	local port=$1 attempt output
	log "checking Firebird on 127.0.0.1:$port"
	for attempt in {1..60}; do
		if output=$(printf 'SELECT 1 FROM RDB$DATABASE;\nQUIT;\n' |
			timeout 10 isql-fb -q -bail "127.0.0.1/$port:$database" 2>&1); then
			return 0
		fi
		if (( attempt % 5 == 0 )); then
			log "Firebird on port $port is not ready (attempt $attempt/60)"
		fi
		sleep 2
	done
	printf 'Firebird on port %s did not become ready. Last error:\n%s\n' "$port" "$output" >&2
	return 1
}

wait_for_firebird "$DB_PORT"

bash "$SCRIPT_DIR/docker.sh"
docker compose --env-file "$SCRIPT_DIR/.env" -f "$SCRIPT_DIR/compose.yaml" up -d --wait
wait_for_firebird "$DB_DOCKER_PORT"
log 'Firebird instances are ready'
