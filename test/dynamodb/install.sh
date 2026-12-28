#!/usr/bin/env bash
SCRIPT_DIR=$(cd "$(dirname "$0")" && pwd)
source "$SCRIPT_DIR/common.sh"

if [[ ! ${DB_PORT:-} =~ ^[0-9]+$ || ! ${DB_DOCKER_PORT:-} =~ ^[0-9]+$ ]]; then
	echo 'DB_PORT and DB_DOCKER_PORT must be numeric ports' >&2
	exit 1
fi
if ! command -v java >/dev/null || ! command -v aws >/dev/null || ! command -v curl >/dev/null; then
	apt_update
	apt_install openjdk-17-jre-headless awscli curl ca-certificates
fi

if [[ ! -f /opt/dumper-dynamodb/DynamoDBLocal.jar ]]; then
	if [[ -e /opt/dumper-dynamodb ]]; then
		echo '/opt/dumper-dynamodb already exists but does not contain DynamoDBLocal.jar' >&2
		exit 1
	fi
	archive=$(mktemp /tmp/dumper-dynamodb.XXXXXXXX)
	trap 'rm -f -- "$archive"' EXIT
	curl -fsSL https://d1ni2b6xgvw0s0.cloudfront.net/v2.x/dynamodb_local_latest.tar.gz -o "$archive"
	checksum=$(curl -fsSL https://d1ni2b6xgvw0s0.cloudfront.net/v2.x/dynamodb_local_latest.tar.gz.sha256)
	printf '%s  %s\n' "${checksum%% *}" "$archive" | sha256sum -c -
	install -d -m 755 /opt/dumper-dynamodb
	tar -xzf "$archive" -C /opt/dumper-dynamodb
fi

install -d -o nobody -g nogroup -m 700 /var/lib/dumper-test-dynamodb
unit=/etc/systemd/system/dumper-test-dynamodb.service
if [[ ! -e $unit ]]; then
	cat > "$unit" <<EOF
[Unit]
Description=Dumper test DynamoDB Local
After=network.target

[Service]
User=nobody
WorkingDirectory=/opt/dumper-dynamodb
ExecStart=/usr/bin/java -Djava.library.path=/opt/dumper-dynamodb/DynamoDBLocal_lib -jar /opt/dumper-dynamodb/DynamoDBLocal.jar -sharedDb -dbPath /var/lib/dumper-test-dynamodb -port $DB_PORT
Restart=on-failure

[Install]
WantedBy=multi-user.target
EOF
	systemctl daemon-reload
fi
systemctl enable --now dumper-test-dynamodb

bash "$SCRIPT_DIR/docker.sh"
log 'building DynamoDB Local image with AWS CLI'
docker compose --env-file "$SCRIPT_DIR/.env" -f "$SCRIPT_DIR/compose.yaml" build dynamodb
log 'preparing the DynamoDB Local Docker volume'
docker compose --env-file "$SCRIPT_DIR/.env" -f "$SCRIPT_DIR/compose.yaml" \
	run --rm --no-deps --user 0:0 --entrypoint /bin/sh dynamodb -c '
		set -eu
		dir=/home/dynamodblocal/data
		contents=$(ls -A "$dir")
		if [ -z "$contents" ]; then
			chown "$(id -u dynamodblocal):$(id -g dynamodblocal)" "$dir"
		fi
	'
if ! docker compose --env-file "$SCRIPT_DIR/.env" -f "$SCRIPT_DIR/compose.yaml" \
	run --rm --no-deps --entrypoint /bin/sh dynamodb -c '
		dir=/home/dynamodblocal/data
		test -w "$dir" && { [ ! -e "$dir/shared-local-instance.db" ] || test -w "$dir/shared-local-instance.db"; }
	'; then
	echo 'DynamoDB Local cannot write to its Docker volume or existing database file; check ownership and permissions.' >&2
	exit 1
fi
docker compose --env-file "$SCRIPT_DIR/.env" -f "$SCRIPT_DIR/compose.yaml" up -d --wait
if ! docker compose --env-file "$SCRIPT_DIR/.env" -f "$SCRIPT_DIR/compose.yaml" \
	exec -T dynamodb aws --version; then
	echo 'AWS CLI is unavailable in the DynamoDB Local container' >&2
	exit 1
fi
for port in "$DB_PORT" "$DB_DOCKER_PORT"; do
	log "checking DynamoDB Local on 127.0.0.1:$port"
	ready=false
	for attempt in {1..15}; do
		if output=$(env AWS_ACCESS_KEY_ID=local AWS_SECRET_ACCESS_KEY=local AWS_EC2_METADATA_DISABLED=true \
			AWS_CONFIG_FILE=/dev/null AWS_SHARED_CREDENTIALS_FILE=/dev/null AWS_MAX_ATTEMPTS=1 \
			NO_PROXY=127.0.0.1,localhost no_proxy=127.0.0.1,localhost \
			aws dynamodb list-tables --region us-east-1 --endpoint-url "http://127.0.0.1:$port" \
			--cli-connect-timeout 2 --cli-read-timeout 3 2>&1); then
			ready=true
			break
		fi
		if [[ $attempt -lt 15 ]]; then
			log "DynamoDB Local on port $port is not ready (attempt $attempt/15)"
			sleep 1
		fi
	done
	if [[ $ready != true ]]; then
		printf 'DynamoDB Local on port %s did not become ready. Last error:\n%s\n' "$port" "$output" >&2
		exit 1
	fi
	log "DynamoDB Local on port $port is ready"
done
log 'DynamoDB Local instances are ready'
