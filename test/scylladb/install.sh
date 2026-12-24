#!/usr/bin/env bash
SCRIPT_DIR=$(cd "$(dirname "$0")" && pwd)
source "$SCRIPT_DIR/common.sh"

[[ $EUID -eq 0 ]] || { echo 'Run this installer as root on a disposable VM' >&2; exit 1; }
if [[ ! ${DB_PORT:-} =~ ^[0-9]{1,5}$ || ! ${DB_DOCKER_PORT:-} =~ ^[0-9]{1,5}$ ]]; then
	echo 'DB_PORT and DB_DOCKER_PORT must be numeric ports' >&2
	exit 1
fi
native_port=$((10#$DB_PORT))
docker_port=$((10#$DB_DOCKER_PORT))
if (( native_port < 1 || native_port > 65535 || docker_port < 1 || docker_port > 65535 || native_port == docker_port )); then
	echo 'DB_PORT and DB_DOCKER_PORT must be different ports between 1 and 65535' >&2
	exit 1
fi
for port in 10000 17000 19042; do
	if (( native_port == port || docker_port == port )); then
		printf 'Port %s is reserved for native ScyllaDB\n' "$port" >&2
		exit 1
	fi
done
. /etc/os-release
if [[ $ID != ubuntu || ! $VERSION_ID =~ ^(22\.04|24\.04|26\.04)$ ]]; then
	echo 'ScyllaDB 2026.4 fixture requires Ubuntu 22.04, 24.04 or 26.04' >&2
	exit 1
fi
config=/etc/scylla/scylla.yaml
memory_config=/etc/scylla.d/memory.conf
marker=/etc/scylla.d/dumper-fixture-ready

fixture_config_matches() {
	local yaml=$1 memory=$2 port=$3 memory_contents
	[[ -f $yaml && ! -L $yaml && -f $memory && ! -L $memory ]] || return 1
	[[ $(grep -c '^cluster_name:' "$yaml") == 1 ]] &&
		grep -Fxq "cluster_name: 'dumper-test-native'" "$yaml" &&
		[[ $(grep -c '^native_transport_port:' "$yaml") == 1 ]] &&
		grep -Fxq "native_transport_port: $port" "$yaml" &&
		[[ $(grep -c '^storage_port:' "$yaml") == 1 ]] &&
		grep -Fxq 'storage_port: 17000' "$yaml" || return 1
	memory_contents=$(<"$memory")
	[[ $memory_contents == 'MEM_CONF="--smp 1 --memory 2G --overprovisioned"' ||
	   $memory_contents == 'MEM_CONF="--smp 1 --memory 2G --overprovisioned 1"' ]]
}

[[ ! -L $marker && ( ! -e $marker || -f $marker ) ]] || { echo 'Invalid fixture marker' >&2; exit 1; }
if installed scylla-server || [[ -e /etc/scylla || -e /var/lib/scylla || -e /etc/apt/sources.list.d/scylla.list || -e /etc/apt/keyrings/scylladb.gpg ]]; then
	if ! installed scylla-server || ! fixture_config_matches "$config" "$memory_config" "$native_port"; then
		echo 'Existing ScyllaDB does not match this fixture; refusing to change it' >&2
		exit 1
	fi
	if [[ ! -f $marker && ${SCYLLA_ADOPT_EXISTING:-0} != 1 ]]; then
		echo 'Fixture marker is missing. To reuse a previously interrupted fixture, set SCYLLA_ADOPT_EXISTING=1 in its .env' >&2
		exit 1
	fi
	log 'Reusing the existing native ScyllaDB fixture'
	if [[ $(<"$memory_config") == 'MEM_CONF="--smp 1 --memory 2G --overprovisioned 1"' ]]; then
		if systemctl is-active --quiet scylla-server; then
			echo 'ScyllaDB is already running with an outdated fixture configuration; inspect it before restarting' >&2
			exit 1
		fi
		printf 'MEM_CONF="--smp 1 --memory 2G --overprovisioned"\n' > "$memory_config"
	fi
else
	listeners=$(ss -ltnH) || { echo 'Unable to inspect listening ports' >&2; exit 1; }
	for port in "$native_port" "$docker_port" 10000 17000 19042; do
		if awk -v port="$port" '{address=$4; sub(/^.*:/, "", address); if (address == port) found=1} END {exit !found}' <<< "$listeners"; then
			printf 'Port %s is already in use. Inspect it with: sudo -A ss -ltnp "sport = :%s"\n' "$port" "$port" >&2
			exit 1
		fi
	done

	apt_update
	apt_install curl ca-certificates gnupg
	install -d /etc/apt/keyrings
	curl -fsSL 'https://keyserver.ubuntu.com/pks/lookup?op=get&search=0xc503c686b007f39e' |
		gpg --dearmor --yes -o /etc/apt/keyrings/scylladb.gpg
	curl -fsSL https://downloads.scylladb.com/deb/debian/scylla-2026.4.list \
		-o /etc/apt/sources.list.d/scylla.list
	apt_update
	systemctl mask scylla-server
	trap 'if ! systemctl unmask scylla-server; then echo "Failed to unmask ScyllaDB" >&2; fi' EXIT
	apt_install scylla
	if [[ $(grep -c "^#cluster_name:" "$config") != 1 ]] || grep -q '^cluster_name:' "$config"; then
		echo 'Unexpected ScyllaDB configuration; refusing to change cluster_name' >&2
		exit 1
	fi
	if [[ $(grep -c '^native_transport_port:' "$config") != 1 ]] ||
		[[ $(grep -c '^# storage_port:' "$config") != 1 ]] || grep -q '^storage_port:' "$config"; then
		echo 'Unexpected ScyllaDB configuration; refusing to change ports' >&2
		exit 1
	fi
	sed -i -e "s/^#cluster_name:.*/cluster_name: 'dumper-test-native'/" \
		-e "s/^native_transport_port:.*/native_transport_port: $native_port/" \
		-e 's/^# storage_port:.*/storage_port: 17000/' "$config"
	scylla_dev_mode_setup --developer-mode 1
	printf 'MEM_CONF="--smp 1 --memory 2G --overprovisioned"\n' > "$memory_config"
	systemctl unmask scylla-server
	trap - EXIT
fi
systemctl enable scylla-server
if systemctl is-failed --quiet scylla-server; then
	systemctl reset-failed scylla-server
fi
systemctl start --no-block scylla-server

log 'Waiting for native ScyllaDB'
command -v cqlsh >/dev/null || { echo 'cqlsh is not installed' >&2; exit 1; }
wait_for_native_cql() {
	local attempt output=''
	for attempt in {1..10}; do
		if systemctl is-failed --quiet scylla-server; then
			echo 'Native ScyllaDB service failed. Inspect: sudo -A journalctl -u scylla-server -n 60 --no-pager' >&2
			return 1
		fi
		if output=$(cqlsh 127.0.0.1 "$native_port" --connect-timeout=3 --request-timeout=5 \
			-e 'SELECT cluster_name FROM system.local' 2>&1); then
			if awk 'NF == 1 && $1 == "dumper-test-native" {found=1} END {exit !found}' <<< "$output"; then
				return 0
			fi
			echo 'The CQL endpoint is not the dumper test cluster' >&2
			return 1
		fi
		if (( attempt % 5 == 0 )); then
			log "Native ScyllaDB on port $native_port is not ready (attempt $attempt/10)"
		fi
		sleep 2
	done
	printf 'Native ScyllaDB on port %s did not become ready. Last error:\n%s\n' "$native_port" "$output" >&2
	return 1
}
wait_for_native_cql
bash "$SCRIPT_DIR/docker.sh"

prepare_docker_data_dir() {
	local data_dir=${SCYLLA_DOCKER_DATA_DIR:-/tmp/scylla-data}
	local image identity uid gid owner first_entry

	while [[ $data_dir != / && $data_dir == */ ]]; do data_dir=${data_dir%/}; done
	if [[ $data_dir != /* || $data_dir == / || -L $data_dir ]]; then
		echo 'SCYLLA_DOCKER_DATA_DIR must be an absolute directory path that is not a symbolic link or /' >&2
		return 1
	fi
	export SCYLLA_DOCKER_DATA_DIR=$data_dir
	image=$(docker compose --env-file "$SCRIPT_DIR/.env" -f "$SCRIPT_DIR/compose.yaml" config --images)
	identity=$(docker run --rm --network none --entrypoint sh "$image" -c 'printf "%s:%s" "$(id -u)" "$(id -g)"')
	if [[ ! $identity =~ ^([0-9]+):([0-9]+)$ ]]; then
		echo 'Unable to determine the ScyllaDB container UID and GID' >&2
		return 1
	fi
	uid=${BASH_REMATCH[1]}
	gid=${BASH_REMATCH[2]}
	mkdir -p -- "$data_dir"
	[[ -d $data_dir && ! -L $data_dir ]] || { echo "Invalid ScyllaDB data directory: $data_dir" >&2; return 1; }
	owner=$(stat -c '%u:%g' -- "$data_dir")
	if [[ $owner != "$uid:$gid" ]]; then
		first_entry=$(find "$data_dir" -mindepth 1 -maxdepth 1 -print -quit)
		if [[ $owner != 0:0 || -n $first_entry ]]; then
			printf 'ScyllaDB data directory %s is not empty or is not owned by root; inspect its permissions before proceeding\n' "$data_dir" >&2
			return 1
		fi
		chown "$uid:$gid" -- "$data_dir"
	fi
}

prepare_docker_data_dir
log 'Starting the ScyllaDB container'
if ! docker compose --env-file "$SCRIPT_DIR/.env" -f "$SCRIPT_DIR/compose.yaml" up -d --wait; then
	if ! docker compose --env-file "$SCRIPT_DIR/.env" -f "$SCRIPT_DIR/compose.yaml" logs --no-color --tail 100 scylladb >&2; then
		echo 'Failed to read ScyllaDB container logs' >&2
	fi
	exit 1
fi
[[ -f $marker ]] || install -m 644 /dev/null "$marker"
log 'ScyllaDB instances are ready'
