#!/usr/bin/env bash
SCRIPT_DIR=$(cd "$(dirname "$0")" && pwd)
source "$SCRIPT_DIR/common.sh"

if [[ -z ${DB_USER:-} || -z ${DB_PASS:-} || -z ${DB_TOKEN:-} || -z ${DB_ORG:-} || -z ${DB_BUCKET:-} || -z ${DB_PORT:-} || -z ${DB_DOCKER_PORT:-} ]]; then
	echo 'InfluxDB user, password, token, organization, bucket and both ports are required' >&2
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

bash "$SCRIPT_DIR/docker.sh"
docker compose --env-file "$SCRIPT_DIR/.env" -f "$SCRIPT_DIR/compose.yaml" up -d --wait
wait_for_influxdb "$DB_DOCKER_PORT"
check_bucket "$DB_DOCKER_PORT"
log 'InfluxDB instances are ready'
