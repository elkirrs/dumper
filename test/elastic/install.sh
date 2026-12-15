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
if ! installed elasticsearch; then
	if [[ -e /etc/elasticsearch/elasticsearch.yml || -L /etc/elasticsearch/elasticsearch.yml ]]; then
		echo 'Existing Elasticsearch configuration found without an installed package; review it before installation' >&2
		exit 1
	fi
	apt_repo elasticsearch https://artifacts.elastic.co/GPG-KEY-elasticsearch \
		'https://artifacts.elastic.co/packages/8.x/apt stable main'
	apt_update
	apt_install elasticsearch=8.17.0
	cat > /etc/elasticsearch/elasticsearch.yml <<EOF
cluster.name: dumper-test-elastic-native
network.host: 127.0.0.1
http.port: $((10#$DB_PORT))
discovery.type: single-node
path.data: /var/lib/elasticsearch
path.logs: /var/log/elasticsearch
path.repo: ["/tmp/dumper-elastic-native"]
xpack.security.enabled: false
xpack.security.autoconfiguration.enabled: false
xpack.security.transport.ssl.enabled: false
xpack.security.http.ssl.enabled: false
EOF
	printf '%s\n' '-Xms512m' '-Xmx512m' > /etc/elasticsearch/jvm.options.d/dumper-test.options
fi
tls_repaired=false
config=/etc/elasticsearch/elasticsearch.yml
if [[ -f $config ]] &&
	grep -qx 'cluster.name: dumper-test-elastic-native' "$config" &&
	grep -qx 'network.host: 127.0.0.1' "$config" &&
	grep -qx 'xpack.security.enabled: false' "$config"; then
	for setting in xpack.security.transport.ssl.enabled xpack.security.http.ssl.enabled; do
		if ! grep -Eq "^[[:space:]]*${setting//./\\.}[[:space:]]*:" "$config"; then
			log "disabling $setting for the local test instance"
			printf '\n%s: false\n' "$setting" >> "$config"
			tls_repaired=true
		fi
	done
fi
if ! id elasticsearch >/dev/null 2>&1; then
	echo 'The Elasticsearch package is installed but its service user is missing; repair the installation' >&2
	exit 1
fi
for target in native container; do
	dir="/tmp/dumper-elastic-$target"
	if [[ -L $dir || ( -e $dir && ! -d $dir ) ]]; then
		printf 'Snapshot path is not a real directory: %s\n' "$dir" >&2
		exit 1
	fi
	if [[ ! -d $dir ]]; then
		if [[ $target == native ]]; then owner=elasticsearch; else owner=1000; fi
		install -d -o "$owner" -m 770 "$dir"
		setfacl -m "u:${SUDO_USER:-root}:rwx,m::rwx" "$dir"
		setfacl -m "d:u:${SUDO_USER:-root}:rwx,d:m::rwx" "$dir"
	fi
done

wait_for_elasticsearch() {
	local port=$1 attempt output
	for attempt in {1..60}; do
		if output=$(curl --noproxy '*' --connect-timeout 2 --max-time 5 -fsS \
			"http://127.0.0.1:$port/_cluster/health" 2>&1); then
			return 0
		fi
		if (( attempt % 5 == 0 )); then
			log "Elasticsearch on port $port is not ready (attempt $attempt/60)"
		fi
		sleep 2
	done
	printf 'Elasticsearch on port %s did not become ready. Last error:\n%s\n' "$port" "$output" >&2
	return 1
}

systemctl enable elasticsearch
if [[ $tls_repaired == true ]]; then
	systemctl restart elasticsearch
else
	systemctl start elasticsearch
fi
log "waiting for native Elasticsearch on port $DB_PORT"
wait_for_elasticsearch "$DB_PORT"

bash "$SCRIPT_DIR/docker.sh"
docker compose --env-file "$SCRIPT_DIR/.env" -f "$SCRIPT_DIR/compose.yaml" up -d --wait
wait_for_elasticsearch "$DB_DOCKER_PORT"
log 'Elasticsearch instances are ready'
