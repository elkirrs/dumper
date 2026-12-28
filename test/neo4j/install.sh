#!/usr/bin/env bash
SCRIPT_DIR=$(cd "$(dirname "$0")" && pwd)
source "$SCRIPT_DIR/common.sh"

if [[ ${DB_USER:-} != neo4j || -z ${DB_PASS:-} || -z ${DB_PORT:-} || -z ${DB_DOCKER_PORT:-} ]]; then
	echo 'DB_USER must be neo4j; DB_PASS and both HTTP ports are required' >&2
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
if (( ${#DB_PASS} < 8 )) || [[ $DB_PASS == neo4j ]]; then
	echo 'DB_PASS must contain at least 8 characters and must not be neo4j' >&2
	exit 1
fi
if ! command -v curl >/dev/null || ! command -v gpg >/dev/null ||
	! command -v setfacl >/dev/null || ! command -v jq >/dev/null; then
	apt_update
	apt_install curl ca-certificates gnupg acl jq
fi
if ! installed neo4j; then
	if command -v neo4j-admin >/dev/null || [[ -e /etc/neo4j || -e /var/lib/neo4j ]]; then
		echo 'Existing Neo4j installation or data found; review it before installing Neo4j Community' >&2
		exit 1
	fi
	apt_update
	apt_install openjdk-21-jre-headless
	apt_repo neo4j https://debian.neo4j.com/neotechnology.gpg.key \
		'https://debian.neo4j.com stable 5'
	apt_update
	apt_install neo4j=1:5.26.35
	systemctl stop neo4j
	java_home="/usr/lib/jvm/java-21-openjdk-$(dpkg --print-architecture)"
	[[ -x $java_home/bin/java ]] || { echo "Java 21 not found at $java_home" >&2; exit 1; }
	config=/etc/neo4j/neo4j.conf
	sed -i -E '/^[[:space:]]*(server\.default_listen_address|server\.http\.enabled|server\.http\.listen_address|server\.http\.advertised_address|server\.https\.enabled|server\.memory\.heap\.initial_size|server\.memory\.heap\.max_size|server\.memory\.pagecache\.size)[[:space:]]*=/d' "$config"
	cat >> "$config" <<EOF

server.default_listen_address=127.0.0.1
server.http.enabled=true
server.http.listen_address=127.0.0.1:$((10#$DB_PORT))
server.http.advertised_address=127.0.0.1:$((10#$DB_PORT))
server.https.enabled=false
server.memory.heap.initial_size=256m
server.memory.heap.max_size=512m
server.memory.pagecache.size=256m
EOF
	install -d /etc/systemd/system/neo4j.service.d
	printf '[Service]\nEnvironment="JAVA_HOME=%s"\n' "$java_home" \
		> /etc/systemd/system/neo4j.service.d/dumper-java.conf
	systemctl daemon-reload
	log 'setting the initial Neo4j password from .env'
	runuser -u neo4j -- env JAVA_HOME="$java_home" NEO4J_CONF=/etc/neo4j \
		neo4j-admin dbms set-initial-password "$DB_PASS" --require-password-change=false
fi
if ! command -v neo4j-admin >/dev/null || ! id neo4j >/dev/null 2>&1; then
	echo 'The Neo4j package is installed but its admin tool or service user is missing; repair the installation' >&2
	exit 1
fi
for target in native container; do
	dir="/tmp/dumper-neo4j/$target"
	if [[ -L /tmp/dumper-neo4j || -L $dir || ( -e $dir && ! -d $dir ) ]]; then
		printf 'Dump path is not a real directory: %s\n' "$dir" >&2
		exit 1
	fi
	if [[ ! -d $dir ]]; then
		if [[ $target == native ]]; then owner=neo4j; else owner=7474; fi
		install -d -o "$owner" -m 770 "$dir"
		setfacl -m "u:${SUDO_USER:-root}:rwx,m::rwx" "$dir"
		setfacl -m "d:u:${SUDO_USER:-root}:rwx,d:m::rwx" "$dir"
	fi
done
wait_for_neo4j() {
	local port=$1 attempt response output='' status
	log "checking Neo4j on 127.0.0.1:$port"
	for attempt in {1..10}; do
		if response=$(curl --noproxy '*' --connect-timeout 2 --max-time 5 -sS \
			--write-out $'\n%{http_code}' \
			--user "$DB_USER:$DB_PASS" -H 'Content-Type: application/json' \
			--data-binary '{"statements":[{"statement":"RETURN 1"}]}' \
			"http://127.0.0.1:$port/db/neo4j/tx/commit" 2>&1); then
			status=${response##*$'\n'}
			output=${response%$'\n'*}
		else
			status=000
			output=$response
		fi
		if [[ $status == 401 || $status == 403 ]] ||
			{ [[ $status == 200 ]] && jq -e 'any(.errors[]?; (.code // "") | startswith("Neo.ClientError.Security."))' <<< "$output" >/dev/null 2>&1; }; then
			printf 'Neo4j authentication or authorization failed on port %s (HTTP %s). Check DB_USER and DB_PASS in test/neo4j/.env against the existing instance; its password was not changed.\n' "$port" "$status" >&2
			return 1
		fi
		if [[ $status == 429 ]]; then
			printf 'Neo4j authentication is rate limited on port %s; wait before retrying and check the existing credentials.\n' "$port" >&2
			return 1
		fi
		if [[ $status == 200 ]] &&
			jq -e '.errors == [] and (.results | type == "array" and length == 1)' <<< "$output" >/dev/null 2>&1; then
			return 0
		fi
		if (( attempt % 5 == 0 )); then
			log "Neo4j on port $port is not ready (attempt $attempt/60)"
		fi
		sleep 2
	done
	printf 'Neo4j on port %s did not become ready. Last error:\n%s\n' "$port" "$output" >&2
	return 1
}

systemctl enable neo4j
systemctl start neo4j
wait_for_neo4j "$DB_PORT"

bash "$SCRIPT_DIR/docker.sh"
docker compose --env-file "$SCRIPT_DIR/.env" -f "$SCRIPT_DIR/compose.yaml" up -d --wait
wait_for_neo4j "$DB_DOCKER_PORT"
log 'Neo4j instances are ready'
