#!/usr/bin/env bash

# Run integration tests against an Ubuntu 26 server.

if [ -z "${BASH_VERSION:-}" ]; then
	exec bash "$0" "$@"
fi
set -Eeuo pipefail

cd "$(dirname "$0")"
selected_db=''
VERBOSE=false
for arg in "$@"; do
	case $arg in
		--verbose)
			if [[ $VERBOSE == true ]]; then
				printf 'The --verbose option was specified more than once.\n' >&2
				exit 2
			fi
			VERBOSE=true ;;
		--db=*)
			if [[ -n $selected_db ]]; then
				printf 'The --db option was specified more than once.\n' >&2
				exit 2
			fi
			selected_db=${arg#--db=}
			if [[ ! $selected_db =~ ^[a-zA-Z0-9_-]+$ || ! -f test/$selected_db/install.sh ]]; then
				printf 'Unknown database: %s\n' "$selected_db" >&2
				exit 2
			fi ;;
		*)
			printf 'Usage: %s [--db=database_name] [--verbose]\n' "$0" >&2
			exit 2 ;;
	esac
done

if [[ ! -f .env ]]; then
	printf 'The .env file was not found in the script directory.\n' >&2
	exit 1
fi
while IFS= read -r line || [[ -n $line ]]; do
	[[ $line =~ ^[[:space:]]*(#|$) ]] && continue
	if [[ ! $line =~ ^[[:space:]]*([A-Za-z_][A-Za-z0-9_]*)[[:space:]]*[:=][[:space:]]*(.*)$ ]]; then
		printf 'Invalid line in .env.\n' >&2
		exit 1
	fi
	key=${BASH_REMATCH[1]}
	value=${BASH_REMATCH[2]}
	value=${value%"${value##*[![:space:]]}"}
	if [[ $value == \"*\" || $value == \'*\' ]]; then
		value=${value:1:${#value}-2}
	fi
	case $key in
		SERVER_HOST|SERVER_USER|SERVER_PORT|SSH_KEY|SSH_PASSPHRASE|SSH_PASSWORD|DUMP_DIR)
			printf -v "$key" '%s' "$value" ;;
		*) printf 'Unknown setting in .env: %s\n' "$key" >&2; exit 1 ;;
	esac
done < .env

SERVER_HOST=${SERVER_HOST:-127.0.0.1}
SERVER_USER=${SERVER_USER:-root}
SERVER_PORT=${SERVER_PORT:-22}
SSH_KEY=${SSH_KEY:-$HOME/.ssh/id_rsa}
SSH_PASSPHRASE=${SSH_PASSPHRASE:-}
SSH_PASSWORD=${SSH_PASSWORD:-}

DUMP_DIR=${DUMP_DIR:-"./dumps/test"}

if [[ -n $selected_db ]]; then
	DBS=("$selected_db")
else
	read -r -a DBS <<< "${DBS:-psql mysql mongo redis cassandra dynamodb elastic firebird influxdb neo4j opensearch sqlite cockroachdb scylladb}"
fi

STEP_INDEX=0
TOTAL_STEPS=$((3 + 5 * ${#DBS[@]}))

if [[ -t 1 ]]; then
	C_STEP=$'\e[1;34m' C_HEAD=$'\e[1;35m' C_OK=$'\e[32m' C_ERR=$'\e[31m' C_DIM=$'\e[2m' C_RST=$'\e[0m'
else
	C_STEP='' C_HEAD='' C_OK='' C_ERR='' C_DIM='' C_RST=''
fi

header() { printf '\n%s========== %s ==========%s\n' "$C_HEAD" "$*" "$C_RST"; }
step() {
	STEP_INDEX=$((STEP_INDEX + 1))
	printf '\n%s[%s] %d/%d %s%s\n' "$C_STEP" "$(date +%H:%M:%S)" "$STEP_INDEX" "$TOTAL_STEPS" "$*" "$C_RST"
}
info() { printf '  %s\n' "$*"; }
ok() { printf '  %sOK %s%s\n' "$C_OK" "$*" "$C_RST"; }
die() { printf '%sFAIL %s%s\n' "$C_ERR" "$*" "$C_RST" >&2; exit 1; }
indent() { while IFS= read -r line; do printf '    %s%s%s\n' "$C_DIM" "$line" "$C_RST"; done; }
q() { printf "'%s'" "${1//\'/\'\'}"; }

DETAIL_OUTPUT=''
TEMP_CONFIG=''
run_detail() {
	if [[ $VERBOSE == true ]]; then
		"$@"
		return $?
	fi

	local status=0
	DETAIL_OUTPUT=$(mktemp "${TMPDIR:-/tmp}/dumper-test-output.XXXXXXXX") || {
		printf 'Error: failed to create a temporary output file.\n' >&2
		return 1
	}
	"$@" > "$DETAIL_OUTPUT" 2>&1 || status=$?
	if [[ $status -ne 0 ]] && ! cat "$DETAIL_OUTPUT" >&2; then
		printf 'Error: failed to read command output.\n' >&2
		status=1
	fi
	if ! rm -f -- "$DETAIL_OUTPUT"; then
		printf 'Error: failed to remove the temporary output file: %s\n' "$DETAIL_OUTPUT" >&2
		status=1
	else
		DETAIL_OUTPUT=''
	fi
	return "$status"
}

ssh_run() {
	local opts=(-p "$SERVER_PORT" -o ConnectTimeout=10 -o StrictHostKeyChecking=accept-new)
	if [[ -n $SSH_PASSWORD ]]; then
		if ! command -v sshpass >/dev/null; then
			printf 'sshpass is required for password-based SSH authentication.\n' >&2
			return 1
		fi
		SSHPASS=$SSH_PASSWORD sshpass -e ssh "${opts[@]}" -o PubkeyAuthentication=no \
			"$SERVER_USER@$SERVER_HOST" "$@"
	else
		ssh "${opts[@]}" -i "$SSH_KEY" -o BatchMode=yes "$SERVER_USER@$SERVER_HOST" "$@"
	fi
}

CLEANUP_DBS=()
CONTAINER_DBS=()
cleanup() {
	local status=$? db failed_db dump_dir="$PWD/dumps/test"
	local -a failed_stops=()
	trap - EXIT
	if [[ -n $TEMP_CONFIG ]]; then
		if ! rm -f -- "$TEMP_CONFIG"; then
			printf 'Error: failed to remove the temporary configuration file: %s\n' "$TEMP_CONFIG" >&2
			[[ $status -ne 0 ]] || status=1
		fi
	fi
	if [[ -n $DETAIL_OUTPUT ]]; then
		if ! cat "$DETAIL_OUTPUT" >&2; then
			printf 'Error: failed to read output from the interrupted command.\n' >&2
			[[ $status -ne 0 ]] || status=1
		fi
		if ! rm -f -- "$DETAIL_OUTPUT"; then
			printf 'Error: failed to remove the temporary output file: %s\n' "$DETAIL_OUTPUT" >&2
			[[ $status -ne 0 ]] || status=1
		fi
		DETAIL_OUTPUT=''
	fi
	for db in "${CONTAINER_DBS[@]-}"; do
		[[ -n $db ]] || continue
		if ! step_cleanup "$db" containers-only; then
			failed_stops+=("$db")
			[[ $status -ne 0 ]] || status=1
		fi
	done
	for db in "${CLEANUP_DBS[@]-}"; do
		[[ -n $db ]] || continue
		for failed_db in "${failed_stops[@]-}"; do
			if [[ $db == "$failed_db" ]]; then
				printf 'Directory /tmp/dumper-test/%s was retained so stopping the containers can be retried.\n' "$db" >&2
				continue 2
			fi
		done
		if ! ssh_run 'target="/tmp/dumper-test/'"$db"'"
			if [ -e "$target" ] || [ -L "$target" ]; then
				find "$target" -depth -delete
			fi'; then
			printf 'Error: failed to remove /tmp/dumper-test/%s on the server.\n' "$db" >&2
			[[ $status -ne 0 ]] || status=1
		fi
	done
	if [[ -L "$PWD/dumps" || -L $dump_dir || ( -e $dump_dir && ! -d $dump_dir ) ]]; then
		printf 'Error: the test dump directory must not be a file or symbolic link: %s\n' "$dump_dir" >&2
		[[ $status -ne 0 ]] || status=1
	elif [[ -d $dump_dir ]]; then
		info "Removing all local test dumps and logs: $dump_dir"
		if ! find "$dump_dir" -mindepth 1 -delete; then
			printf 'Error: failed to clean the test dump directory: %s\n' "$dump_dir" >&2
			[[ $status -ne 0 ]] || status=1
		fi
	fi
	exit "$status"
}
# trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
trap 'exit 129' HUP

step_connect() {
	step 'Connecting to the server'
	printf 'Connecting to %s@%s:%s...\n' "$SERVER_USER" "$SERVER_HOST" "$SERVER_PORT"
	ssh_run true || return $?
	printf 'Connection successful.\n'
}

step_build() {
	step 'Building dumper'
	info '$ make build'
	run_detail make build || die 'Failed to build dumper'
	[[ -x ./dumper ]] || die 'make build did not create ./dumper'
	ok "$(./dumper -version | tr '\n' ' ')"
}

step_copy_files() {
	local db=$1 copy_failed=false copy_result
	[[ $db =~ ^[a-zA-Z0-9_-]+$ ]] || die "Invalid database name: $db"
	step "[$db] Copying files"
	[[ -d test/$db ]] || die "Database directory not found: test/$db"
	[[ -f test/common.sh ]] || die 'Shared script not found: test/common.sh'
	[[ -f test/docker.sh ]] || die 'Docker script not found: test/docker.sh'
	[[ -f test/conf.yml ]] || die 'Shared configuration not found: test/conf.yml'
	[[ -f test/$db/.env || -f test/$db/.env.example ]] ||
		die "Environment file not found: test/$db/.env or test/$db/.env.example"
	[[ -f test/$db/dumper.yml ]] || die "Configuration file not found: test/$db/dumper.yml"
	TEMP_CONFIG=$(mktemp "${TMPDIR:-/tmp}/dumper-test-config.XXXXXXXX") ||
		die 'Failed to create a temporary configuration file'
	if ! { cat test/conf.yml && printf '\n' && cat "test/$db/dumper.yml"; } > "$TEMP_CONFIG"; then
		die "[$db] Failed to merge configuration files"
	fi
	info "Copying test/$db, test/common.sh and test/docker.sh to the server"
	REMOTE_DIR="/tmp/dumper-test/$db"
	if ! copy_result=$(COPYFILE_DISABLE=1 tar --no-xattrs -cf - -C "test/$db" . -C "$PWD/test" common.sh docker.sh |
		ssh_run 'target="/tmp/dumper-test/'"$db"'"
		mkdir -p /tmp/dumper-test || exit 1
		if [ -L "$target" ]; then
			printf "The destination directory must not be a symbolic link: %s\n" "$target" >&2
			exit 1
		fi
		if [ -d "$target" ]; then
			printf "existing\n"
		else
			mkdir "$target" || exit 1
			printf "created\n"
		fi
		tar -C "$target" -xf - || exit 1
		if [ -f "$target/.env.example" ] &&
			[ ! -e "$target/.env" ] && [ ! -L "$target/.env" ]; then
			mv -- "$target/.env.example" "$target/.env" || exit 1
		fi'); then
		copy_failed=true
	fi
	if [[ $copy_result == created ]]; then
		CLEANUP_DBS+=("$db")
	elif [[ -n $copy_result && $copy_result != existing ]]; then
		die "[$db] Unexpected response from the server: $copy_result"
	fi
	if [[ $copy_failed == true || -z $copy_result ]]; then
		die "[$db] Failed to copy files to the server"
	fi
	ok "Files for $db copied to the server: $REMOTE_DIR"
}

step_install() {
	local db=$1 script sudo_cmd=''
	[[ $db =~ ^[a-zA-Z0-9_-]+$ ]] || die "Invalid database name: $db"
	script="/tmp/dumper-test/$db/install.sh"
	step "[$db] Installing"
	info "Running $script on the server"
	[[ $SERVER_USER == root ]] || sudo_cmd='sudo -A '
	if [[ -f test/$db/compose.yaml ]]; then
		CONTAINER_DBS+=("$db")
	fi
	if ! run_detail ssh_run "${sudo_cmd}bash -e -o pipefail '$script'"; then
		die "[$db] Failed to run the installation script: $script"
	fi
	ok "$db installed"
}

step_seed() {
	local db=$1 dir
	[[ $db =~ ^[a-zA-Z0-9_-]+$ ]] || die "Invalid database name: $db"
	dir="/tmp/dumper-test/$db"
	step "[$db] Seeding data"
	if ! run_detail ssh_run "bash -e -c 'set -a; source \"$dir/.env\"; set +a; python3 \"$dir/seed.py\"'"; then
		die "[$db] Failed to seed the database"
	fi
	ok "$db seeded"
}


step_dump() {
	local db=$1 config reference count listing s hash name
	[[ $db =~ ^[a-zA-Z0-9_-]+$ ]] || die "Invalid database name: $db"
	config=$TEMP_CONFIG
	step "[$db] Creating dumps"
	[[ -f $config ]] || die "Configuration file not found: $config"
	mkdir -p "$DUMP_DIR/logs"
	info "\$ ./dumper --config $config --all"
	run_detail ./dumper --config "$config" --all --file-log "$DUMP_DIR/$db/dumper.log" ||
		die "[$db] dumper failed, log: $DUMP_DIR/$db/dumper.log; files in dumps/test will be removed on exit"
	if ! rm -f -- "$TEMP_CONFIG"; then
		die "[$db] Failed to remove the temporary configuration file: $TEMP_CONFIG"
	fi
	TEMP_CONFIG=''
}

step_cleanup() {
	local db=$1 mode=${2:-all} index=0 pending sudo_cmd=''
	[[ $db =~ ^[a-zA-Z0-9_-]+$ ]] || { printf 'Invalid database name: %s\n' "$db" >&2; return 1; }
	step "[$db] Cleaning up"
	[[ $SERVER_USER == root ]] || sudo_cmd='sudo -A '
	for pending in "${CONTAINER_DBS[@]-}"; do
		if [[ $pending == "$db" ]]; then
			info "[$db] Stopping Docker Compose"
			if ! run_detail ssh_run "${sudo_cmd}docker compose --env-file '/tmp/dumper-test/$db/.env' -f '/tmp/dumper-test/$db/compose.yaml' stop"; then
				printf 'Error: failed to stop containers for %s on the server.\n' "$db" >&2
				return 1
			fi
			CONTAINER_DBS[$index]=''
		fi
		index=$((index + 1))
	done
	if [[ $mode == all ]]; then
		if ! rm -rf "$DUMP_DIR/$db"; then
			printf 'Error: failed to remove dumps for %s.\n' "$db" >&2
			return 1
		fi
	fi
	ok "[$db] Cleanup complete"
}

step_done () {
	step 'All tests passed:'"$C_OK" "${DBS[*]}" "$C_RST"
}


if ! step_connect; then
	printf 'Error: failed to connect to the server %s@%s:%s.\n' "$SERVER_USER" "$SERVER_HOST" "$SERVER_PORT" >&2
	exit 1
fi

step_build

for db in "${DBS[@]}"; do
	header "$db"
	step_copy_files "$db"
	step_install "$db"
	step_seed "$db"
	step_dump "$db"
	# step_cleanup "$db"
done

step_done
