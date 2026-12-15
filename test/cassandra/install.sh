#!/usr/bin/env bash
SCRIPT_DIR=$(cd "$(dirname "$0")" && pwd)
source "$SCRIPT_DIR/common.sh"

if [[ ! ${DB_PORT:-} =~ ^[0-9]{1,5}$ || ! ${DB_DOCKER_PORT:-} =~ ^[0-9]{1,5}$ ]]; then
	echo 'DB_PORT and DB_DOCKER_PORT must be numeric ports' >&2
	exit 1
fi
if (( 10#$DB_PORT < 1 || 10#$DB_PORT > 65535 || 10#$DB_DOCKER_PORT < 1 || 10#$DB_DOCKER_PORT > 65535 || 10#$DB_PORT == 10#$DB_DOCKER_PORT )); then
	echo 'DB_PORT and DB_DOCKER_PORT must be different ports between 1 and 65535' >&2
	exit 1
fi
if ! installed cassandra; then
	apt_update
	apt_install openjdk-17-jre-headless python3 curl ca-certificates gnupg
	apt_repo apache-cassandra https://downloads.apache.org/cassandra/KEYS \
		'https://debian.cassandra.apache.org 50x main'
	apt_update
	apt_install cassandra
	java_home="/usr/lib/jvm/java-17-openjdk-$(dpkg --print-architecture)"
	[[ -x $java_home/bin/java ]] || { echo "Java 17 not found at $java_home" >&2; exit 1; }
	install -d /etc/systemd/system/cassandra.service.d
	printf '[Service]\nEnvironment="JAVA_HOME=%s"\n' "$java_home" \
		> /etc/systemd/system/cassandra.service.d/dumper-java.conf
	sed -i -E "s/^native_transport_port:[[:space:]]*[0-9]+/native_transport_port: $((10#$DB_PORT))/" /etc/cassandra/cassandra.yaml
	systemctl daemon-reload
	systemctl restart cassandra
fi
if ! command -v nodetool >/dev/null; then
	echo 'The Cassandra installation does not provide nodetool; repair the installed package' >&2
	exit 1
fi
systemctl enable --now cassandra
bash "$SCRIPT_DIR/docker.sh"
docker pull cassandra:5.0

wait_for_cql() {
	local port=$1 attempt output
	for attempt in {1..60}; do
		if output=$(bash "$SCRIPT_DIR/cqlsh.sh" 127.0.0.1 "$port" \
			--connect-timeout=3 --request-timeout=5 \
			-e 'SELECT release_version FROM system.local' 2>&1); then
			return 0
		fi
		if (( attempt % 5 == 0 )); then
			log "Cassandra on port $port is not ready (attempt $attempt/60)"
		fi
		sleep 2
	done
	printf 'Cassandra on port %s did not become ready. Last error:\n%s\n' "$port" "$output" >&2
	return 1
}

log "waiting for native Cassandra on port $DB_PORT"
wait_for_cql "$DB_PORT"

if ! command -v setfacl >/dev/null; then
	apt_update
	apt_install acl
fi
dir=/tmp/dumper-cassandra-container
if [[ -L $dir || ( -e $dir && ! -d $dir ) ]]; then
	echo "Container data path is not a real directory: $dir" >&2
	exit 1
fi
if [[ ! -d $dir ]]; then
	owner=$(docker compose --env-file "$SCRIPT_DIR/.env" -f "$SCRIPT_DIR/compose.yaml" \
		run --rm --no-deps --entrypoint id cassandra -u cassandra)
	[[ $owner =~ ^[0-9]+$ ]] || { echo 'Cannot determine Cassandra container UID' >&2; exit 1; }
	install -d -o "$owner" -m 770 "$dir"
	setfacl -m "u:${SUDO_USER:-root}:rwx,m::rwx" "$dir"
	setfacl -m "d:u:${SUDO_USER:-root}:rwx,d:m::rwx" "$dir"
fi

ssh_user=${SUDO_USER:-root}
if ! runuser -u "$ssh_user" -- test -x /var/lib/cassandra; then
	setfacl -m "u:$ssh_user:--x" /var/lib/cassandra
fi
for data_dir in /var/lib/cassandra/data /tmp/dumper-cassandra-container; do
	if [[ -L $data_dir || ! -d $data_dir ]]; then
		printf 'Cassandra data directory is missing or is a symbolic link: %s\n' "$data_dir" >&2
		exit 1
	fi
	log "granting snapshot access to $ssh_user in $data_dir"
	setfacl -m "u:$ssh_user:rwx" "$data_dir"
	setfacl -m "d:u:$ssh_user:r-x" "$data_dir"
	keyspace_dir="$data_dir/dumper_test"
	if [[ -L $keyspace_dir ]]; then
		printf 'Cassandra test keyspace must not be a symbolic link: %s\n' "$keyspace_dir" >&2
		exit 1
	fi
	if [[ -d $keyspace_dir ]]; then
		setfacl -R -P -m "u:$ssh_user:rX" "$keyspace_dir"
		find "$keyspace_dir" -type d -exec setfacl -m "d:u:$ssh_user:r-x" {} +
	fi
done
log 'starting Cassandra container'
docker compose --env-file "$SCRIPT_DIR/.env" -f "$SCRIPT_DIR/compose.yaml" up -d --wait
wait_for_cql "$DB_DOCKER_PORT"
log 'Cassandra instances are ready'
