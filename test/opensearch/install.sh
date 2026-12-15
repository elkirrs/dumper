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
if ! command -v curl >/dev/null || ! command -v gpg >/dev/null || ! command -v setfacl >/dev/null; then
	apt_update
	apt_install curl ca-certificates gnupg acl
fi
configure_native=false
if installed opensearch; then
	package_status=$(dpkg-query -W -f='${db:Status-Status}' opensearch)
	case "$package_status" in
		installed) ;;
		unpacked|half-configured)
			package_version=$(dpkg-query -W -f='${Version}' opensearch)
			if [[ $package_version != 2.17.1 ]]; then
				echo 'An incomplete OpenSearch installation with a different version requires manual repair' >&2
				exit 1
			fi
			log 'completing the interrupted OpenSearch 2.17.1 installation'
			configure_native=true
			;;
		*)
			printf 'OpenSearch package state requires manual repair: %s\n' "$package_status" >&2
			exit 1
			;;
	esac
else
	if [[ -e /etc/opensearch || -L /etc/opensearch || -e /var/lib/opensearch || -L /var/lib/opensearch ]]; then
		echo 'Existing OpenSearch configuration or data found without an installed package; review it before installation' >&2
		exit 1
	fi
	configure_native=true
fi
if [[ $configure_native == true ]]; then
	apt_repo opensearch https://artifacts.opensearch.org/publickeys/opensearch.pgp \
		'https://artifacts.opensearch.org/releases/bundle/opensearch/2.x/apt stable main'
	apt_update
	OPENSEARCH_INITIAL_ADMIN_PASSWORD="Aa1!$(od -An -N24 -tx1 /dev/urandom | tr -d ' \n')" \
		apt_install opensearch=2.17.1
	cat > /etc/opensearch/opensearch.yml <<EOF
cluster.name: dumper-test-opensearch-native
network.host: 127.0.0.1
http.port: $((10#$DB_PORT))
discovery.type: single-node
path.data: /var/lib/opensearch
path.logs: /var/log/opensearch
path.repo: ["/tmp/dumper-opensearch-native"]
plugins.security.disabled: true
EOF
	install -d /etc/opensearch/jvm.options.d
	printf '%s\n' '-Xms512m' '-Xmx512m' > /etc/opensearch/jvm.options.d/dumper-test.options
fi
if ! id opensearch >/dev/null 2>&1; then
	echo 'The OpenSearch package is installed but its service user is missing; repair the installation' >&2
	exit 1
fi
for target in native container; do
	dir="/tmp/dumper-opensearch-$target"
	if [[ -L $dir || ( -e $dir && ! -d $dir ) ]]; then
		printf 'Snapshot path is not a real directory: %s\n' "$dir" >&2
		exit 1
	fi
	if [[ ! -d $dir ]]; then
		if [[ $target == native ]]; then owner=opensearch; else owner=1000; fi
		install -d -o "$owner" -m 770 "$dir"
		setfacl -m "u:${SUDO_USER:-root}:rwx,m::rwx" "$dir"
		setfacl -m "d:u:${SUDO_USER:-root}:rwx,d:m::rwx" "$dir"
	fi
done
wait_for_opensearch() {
	local port=$1 attempt output
	log "checking OpenSearch on 127.0.0.1:$port"
	for attempt in {1..60}; do
		if output=$(curl --noproxy '*' --connect-timeout 2 --max-time 5 -fsS \
			"http://127.0.0.1:$port/_cluster/health" 2>&1); then
			return 0
		fi
		if (( attempt % 5 == 0 )); then
			log "OpenSearch on port $port is not ready (attempt $attempt/60)"
		fi
		sleep 2
	done
	printf 'OpenSearch on port %s did not become ready. Last error:\n%s\n' "$port" "$output" >&2
	return 1
}

systemctl enable opensearch
systemctl start opensearch
wait_for_opensearch "$DB_PORT"

bash "$SCRIPT_DIR/docker.sh"
docker compose --env-file "$SCRIPT_DIR/.env" -f "$SCRIPT_DIR/compose.yaml" up -d --wait
wait_for_opensearch "$DB_DOCKER_PORT"
log 'OpenSearch instances are ready'
