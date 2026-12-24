#!/usr/bin/env bash
SCRIPT_DIR=$(cd "$(dirname "$0")" && pwd)
source "$SCRIPT_DIR/common.sh"

DB3_PORT=${DB3_PORT:-8181}
DB3_DOCKER_PORT=${DB3_DOCKER_PORT:-8182}
export DB3_DOCKER_PORT

if [[ -z ${DB_USER:-} || -z ${DB_PASS:-} || -z ${DB_TOKEN:-} || -z ${DB_ORG:-} || -z ${DB_BUCKET:-} || -z ${DB_PORT:-} || -z ${DB_DOCKER_PORT:-} ]]; then
	echo 'InfluxDB user, password, token, organization, bucket and both ports are required' >&2
	exit 1
fi
ports=("$DB_PORT" "$DB_DOCKER_PORT" "$DB3_PORT" "$DB3_DOCKER_PORT")
for ((i = 0; i < ${#ports[@]}; i++)); do
	if [[ ! ${ports[i]} =~ ^[0-9]{1,5}$ ]] || (( 10#${ports[i]} < 1 || 10#${ports[i]} > 65535 )); then
		echo 'InfluxDB 2.x and 3.x ports must be numeric ports between 1 and 65535' >&2
		exit 1
	fi
	for ((j = 0; j < i; j++)); do
		if (( 10#${ports[i]} == 10#${ports[j]} )); then
			echo 'InfluxDB 2.x and 3.x ports must all be different' >&2
			exit 1
		fi
	done
done
if (( ${#DB_PASS} < 8 )); then
	echo 'InfluxDB requires DB_PASS to contain at least 8 characters' >&2
	exit 1
fi
if ! command -v curl >/dev/null || ! command -v gpg >/dev/null || ! command -v jq >/dev/null; then
	apt_update
	apt_install curl ca-certificates gnupg jq
fi

new_install=false
if ! installed influxdb2; then
	if command -v influxd >/dev/null || installed influxdb ||
		[[ -e /etc/influxdb || -e /etc/influxdb2 || -e /var/lib/influxdb || -e /var/lib/influxdb2 ]]; then
		echo 'Existing InfluxDB installation or data found; configure a native InfluxDB 2.x package before continuing' >&2
		exit 1
	fi
	new_install=true
fi
if [[ $new_install == true ]] || ! command -v influx >/dev/null; then
	apt_repo influxdata https://repos.influxdata.com/influxdata-archive.key \
		'https://repos.influxdata.com/debian stable main'
	apt_update
	if [[ $new_install == true ]]; then
		apt_install influxdb2=2.7.12-3 influxdb2-cli
		install -d /etc/systemd/system/influxdb.service.d
		cat > /etc/systemd/system/influxdb.service.d/dumper-test.conf <<EOF
[Service]
Environment="INFLUXD_HTTP_BIND_ADDRESS=127.0.0.1:$((10#$DB_PORT))"
EOF
		systemctl daemon-reload
		systemctl restart influxdb
	else
		apt_install influxdb2-cli
	fi
fi

wait_for_influxdb() {
	local port=$1 attempt output
	log "checking InfluxDB on 127.0.0.1:$port"
	for attempt in {1..60}; do
		if output=$(curl --noproxy '*' --connect-timeout 2 --max-time 5 -fsS \
			"http://127.0.0.1:$port/health" 2>&1); then
			return 0
		fi
		if (( attempt % 5 == 0 )); then
			log "InfluxDB on port $port is not ready (attempt $attempt/60)"
		fi
		sleep 2
	done
	printf 'InfluxDB on port %s did not become ready. Last error:\n%s\n' "$port" "$output" >&2
	return 1
}

check_bucket() {
	local port=$1
	log "checking InfluxDB credentials and bucket on port $port"
	if ! INFLUX_TOKEN=$DB_TOKEN NO_PROXY=127.0.0.1 no_proxy=127.0.0.1 \
		timeout 30 influx bucket list --host "http://127.0.0.1:$port" \
		--org "$DB_ORG" --name "$DB_BUCKET" --json |
		jq -e 'length > 0' >/dev/null; then
		echo 'InfluxDB token, organization or bucket does not match .env; existing credentials are not overwritten' >&2
		return 1
	fi
}

systemctl enable influxdb
systemctl start influxdb
wait_for_influxdb "$DB_PORT"
setup_allowed=$(curl --noproxy '*' --connect-timeout 2 --max-time 5 -fsS \
	"http://127.0.0.1:$DB_PORT/api/v2/setup" |
	jq -er 'if .allowed == true then "true" elif .allowed == false then "false" else error("Invalid InfluxDB setup response") end')
if [[ $setup_allowed == true ]]; then
	log 'initializing native InfluxDB from .env'
	export DB_USER DB_PASS DB_ORG DB_BUCKET DB_TOKEN
	jq -n '{username: env.DB_USER, password: env.DB_PASS, org: env.DB_ORG, bucket: env.DB_BUCKET, token: env.DB_TOKEN}' |
		curl --noproxy '*' --connect-timeout 2 --max-time 30 -fsS \
			-H 'Content-Type: application/json' --data-binary @- \
			"http://127.0.0.1:$DB_PORT/api/v2/setup" >/dev/null
fi
check_bucket "$DB_PORT"

if ! installed influxdb3-core; then
	if installed influxdb3-enterprise || command -v influxdb3 >/dev/null ||
		[[ -e /etc/influxdb3 || -e /var/lib/influxdb3 ]]; then
		echo 'Existing InfluxDB 3 installation or data found; prepare InfluxDB 3 Core manually' >&2
		exit 1
	fi
	apt_repo influxdata https://repos.influxdata.com/influxdata-archive.key \
		'https://repos.influxdata.com/debian stable main'
	apt_update
	apt_install --no-remove influxdb3-core=3.11.11-1
	install -d /etc/systemd/system/influxdb3-core.service.d
	cat > /etc/systemd/system/influxdb3-core.service.d/dumper-test.conf <<EOF
[Service]
Environment="INFLUXDB3_HTTP_BIND_ADDR=127.0.0.1:$((10#$DB3_PORT))"
Environment="INFLUXDB3_DISABLE_AUTHZ=health,ping"
EOF
	systemctl daemon-reload
fi
if ! command -v influxdb3 >/dev/null; then
	echo 'InfluxDB 3 Core is installed but its executable is missing; repair the installation' >&2
	exit 1
fi
systemctl enable influxdb3-core
systemctl start influxdb3-core

wait_for_influxdb3() {
	local port=$1 attempt output
	log "checking InfluxDB 3 Core on 127.0.0.1:$port"
	for attempt in {1..60}; do
		if output=$(curl --noproxy '*' --connect-timeout 2 --max-time 5 -fsS \
			"http://127.0.0.1:$port/ping" 2>&1) &&
			jq -e '.version | startswith("3.")' <<< "$output" >/dev/null 2>&1; then
			return 0
		fi
		if (( attempt % 5 == 0 )); then
			log "InfluxDB 3 Core on port $port is not ready (attempt $attempt/60)"
		fi
		sleep 2
	done
	printf 'InfluxDB 3 Core on port %s did not become ready. Check its service and ping authorization. Last response:\n%s\n' "$port" "$output" >&2
	return 1
}

report_influxdb_instance() {
	local label=$1 port=$2 endpoint=$3 version
	local -a headers=(-H 'Accept: application/json')
	if [[ $endpoint == health ]]; then
		headers+=(-H "Authorization: Token $DB_TOKEN")
	fi
	if ! version=$(curl --noproxy '*' --connect-timeout 2 --max-time 5 -fsS \
		"${headers[@]}" "http://127.0.0.1:$port/$endpoint" |
		jq -er '.version | select(type == "string" and length > 0)'); then
		printf 'Failed to retrieve InfluxDB version for %s on port %s\n' "$label" "$port" >&2
		return 1
	fi
	log "InfluxDB $version ($label): 127.0.0.1:$port"
}

wait_for_influxdb3 "$DB3_PORT"

bash "$SCRIPT_DIR/docker.sh"
docker compose --env-file "$SCRIPT_DIR/.env" -f "$SCRIPT_DIR/compose.yaml" up -d --wait
wait_for_influxdb "$DB_DOCKER_PORT"
check_bucket "$DB_DOCKER_PORT"
wait_for_influxdb3 "$DB3_DOCKER_PORT"
log 'InfluxDB instances are ready:'
report_influxdb_instance '2.x native' "$DB_PORT" health
report_influxdb_instance '2.x Docker' "$DB_DOCKER_PORT" health
report_influxdb_instance '3.x native' "$DB3_PORT" ping
report_influxdb_instance '3.x Docker' "$DB3_DOCKER_PORT" ping
