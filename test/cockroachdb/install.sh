#!/usr/bin/env bash
SCRIPT_DIR=$(cd "$(dirname "$0")" && pwd)
source "$SCRIPT_DIR/common.sh"

if [[ ${DB_NAME:-} != cockroachdb_test ]]; then
	echo 'DB_NAME must be cockroachdb_test' >&2
	exit 1
fi
ports=("${DB_PORT:-}" "${DB_DOCKER_PORT:-}" "${HTTP_PORT:-}" "${HTTP_DOCKER_PORT:-}")
for port in "${ports[@]}"; do
	if [[ ! $port =~ ^[0-9]{1,5}$ ]] || (( 10#$port < 1 || 10#$port > 65535 )); then
		echo 'All SQL and HTTP ports must be numbers between 1 and 65535' >&2
		exit 1
	fi
done
for ((i = 0; i < ${#ports[@]}; i++)); do
	for ((j = i + 1; j < ${#ports[@]}; j++)); do
		if (( 10#${ports[i]} == 10#${ports[j]} )); then
			echo 'All SQL and HTTP ports must be different' >&2
			exit 1
		fi
	done
done
db_user=${SUDO_USER:-root}
db_uid=$(id -u "$db_user")
db_gid=$(id -g "$db_user")
export COCKROACH_UID=$db_uid COCKROACH_GID=$db_gid

case $(uname -m) in
	x86_64) arch=amd64; checksum=a3c33cf94764b2f833d4e86c5cc93aa1d8951daa5552e15a1f863f58f0bf4b96 ;;
	aarch64) arch=arm64; checksum=20fe6761a017ca0bd37a45d2a3e8cd7262da57d3f8d48b414ce0987816c55e1d ;;
	*) echo 'CockroachDB fixture supports only amd64 and arm64' >&2; exit 1 ;;
esac
version=v25.4.23
binary_dir="/opt/dumper-test-cockroachdb-$version"
data_dir=/var/lib/dumper-test-cockroachdb
unit=/etc/systemd/system/dumper-test-cockroachdb.service

if ! command -v curl >/dev/null || ! command -v sha256sum >/dev/null || ! command -v ss >/dev/null; then
	apt_update
	apt_install curl ca-certificates coreutils iproute2
fi
tmp_dir=$(mktemp -d)
trap 'rm -rf -- "$tmp_dir"' EXIT

if [[ -L $binary_dir || ( -e $binary_dir && ( ! -d $binary_dir || -L $binary_dir/cockroach || ! -x $binary_dir/cockroach ) ) ]]; then
	echo "Unexpected existing installation: $binary_dir" >&2
	exit 1
fi
repair=false
if [[ -d $binary_dir ]]; then
	if ! untrusted=$(find "$binary_dir" ! -user root -print -quit); then
		echo "Failed to inspect ownership of $binary_dir" >&2
		exit 1
	fi
	if [[ -n $untrusted ]]; then
		if systemctl is-active --quiet dumper-test-cockroachdb.service; then
			echo 'Cannot replace an untrusted CockroachDB installation while its test service is running' >&2
			exit 1
		fi
		repair=true
	fi
fi
if [[ ! -e $binary_dir || $repair == true ]]; then
	archive="cockroach-$version.linux-$arch.tgz"
	log "downloading CockroachDB $version ($arch)"
	curl -fsSL "https://binaries.cockroachdb.com/$archive" -o "$tmp_dir/$archive"
	printf '%s  %s\n' "$checksum" "$tmp_dir/$archive" | sha256sum -c
	mkdir "$tmp_dir/binary"
	tar -xzf "$tmp_dir/$archive" --no-same-owner --no-same-permissions --strip-components=1 -C "$tmp_dir/binary"
	if [[ $repair == true ]]; then
		quarantine=$(mktemp -d /opt/dumper-test-cockroachdb-previous.XXXXXXXX)
		mv -T "$binary_dir" "$quarantine/installation"
		log "preserved the previous installation at $quarantine/installation"
	fi
	mv -T "$tmp_dir/binary" "$binary_dir"
fi
if ! untrusted=$(find "$binary_dir" ! -user root -print -quit); then
	echo "Failed to inspect ownership of $binary_dir" >&2
	exit 1
fi
if [[ -n $untrusted ]]; then
	echo "CockroachDB installation must be owned by root: $binary_dir" >&2
	exit 1
fi
if [[ $("$binary_dir/cockroach" version --build-tag) != "$version" ]]; then
	echo "Unexpected CockroachDB version in $binary_dir" >&2
	exit 1
fi

for dir in "$data_dir" "$data_dir/native-data" "$data_dir/native-extern" "$data_dir/docker-data" "$data_dir/docker-extern"; do
	if [[ -L $dir || ( -e $dir && ! -d $dir ) ]]; then
		echo "Invalid test directory: $dir" >&2
		exit 1
	fi
	if [[ ! -e $dir ]]; then
		install -d -m 700 -o "$db_uid" -g "$db_gid" "$dir"
	elif [[ $(stat -c '%u:%g' "$dir") != "$db_uid:$db_gid" ]]; then
		echo "Test directory has an unexpected owner or group: $dir" >&2
		exit 1
	fi
done

cat > "$tmp_dir/service" <<EOF
[Unit]
Description=Dumper test CockroachDB single-node cluster
After=network.target

[Service]
User=$db_user
ExecStart=$binary_dir/cockroach start-single-node --insecure --listen-addr=127.0.0.1:$DB_PORT --http-addr=127.0.0.1:$HTTP_PORT --store=$data_dir/native-data --external-io-dir=$data_dir/native-extern
Restart=on-failure

[Install]
WantedBy=multi-user.target
EOF
if [[ -L $unit || ( -e $unit && ! -f $unit ) ]]; then
	echo "Unexpected existing service path: $unit" >&2
	exit 1
fi
if [[ -e $unit ]]; then
	if ! cmp -s "$tmp_dir/service" "$unit"; then
		echo "Existing service configuration differs: $unit" >&2
		exit 1
	fi
else
	install -m 644 "$tmp_dir/service" "$unit"
	systemctl daemon-reload
fi
if ! systemctl is-active --quiet dumper-test-cockroachdb.service; then
	for port in "$DB_PORT" "$HTTP_PORT"; do
		if [[ -n $(ss -H -ltn "sport = :$port") ]]; then
			echo "Native CockroachDB port is already in use: $port" >&2
			exit 1
		fi
	done
fi
systemctl start dumper-test-cockroachdb.service
native_ready() {
	systemctl is-active --quiet dumper-test-cockroachdb.service &&
		"$binary_dir/cockroach" sql --insecure --host="127.0.0.1:$DB_PORT" --execute='SELECT 1'
}
wait_for native_ready

bash "$SCRIPT_DIR/docker.sh"
if ! docker compose --env-file "$SCRIPT_DIR/.env" -f "$SCRIPT_DIR/compose.yaml" up -d --wait; then
	if ! docker compose --env-file "$SCRIPT_DIR/.env" -f "$SCRIPT_DIR/compose.yaml" logs --no-color --tail 100 >&2; then
		echo 'Failed to read CockroachDB container logs' >&2
	fi
	exit 1
fi
wait_for "$binary_dir/cockroach" sql --insecure --host="127.0.0.1:$DB_DOCKER_PORT" --execute='SELECT 1'
log 'CockroachDB native and Docker test instances are ready'
