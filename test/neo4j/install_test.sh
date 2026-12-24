#!/usr/bin/env bash
set -Eeuo pipefail

test_dir=$(cd "$(dirname "$0")" && pwd)
tmp_dir=$(mktemp -d "${TMPDIR:-/tmp}/dumper-neo4j-test.XXXXXXXX")
trap 'rm -f -- "$tmp_dir/calls"; rmdir -- "$tmp_dir"' EXIT
source <(sed -n '/^wait_for_neo4j() {/,/^}/p' "$test_dir/install.sh")

DB_USER=neo4j
DB_PASS=testpassword
log() { printf '%s\n' "$*"; }
sleep() { :; }
curl() {
	printf 'call\n' >> "$tmp_dir/calls"
	case $scenario in
		ready) printf '{"errors":[],"results":[{}]}\n200' ;;
		unauthorized) printf '{"errors":[]}\n401' ;;
		forbidden) printf '{"errors":[]}\n403' ;;
		rate_limited) printf '{"errors":[]}\n429' ;;
		expired) printf '{"errors":[{"code":"Neo.ClientError.Security.CredentialsExpired"}]}\n200' ;;
		retry)
			if (( $(wc -l < "$tmp_dir/calls") < 3 )); then
				printf 'connection refused\n000'
				return 7
			else
				printf '{"errors":[],"results":[{}]}\n200'
			fi
			;;
		timeout) printf 'connection refused\n000'; return 7 ;;
	esac
}

run_case() {
	local expected_status=$1 expected_calls=$2 expected_message=$3 status output calls
	: > "$tmp_dir/calls"
	if output=$(wait_for_neo4j 7474 2>&1); then status=0; else status=$?; fi
	calls=$(wc -l < "$tmp_dir/calls")
	if (( status != expected_status || calls != expected_calls )) ||
		[[ $output != *"$expected_message"* || $output == *"$DB_PASS"* ]]; then
		printf 'Failed %s: status=%s calls=%s output=%s\n' "$scenario" "$status" "$calls" "$output" >&2
		exit 1
	fi
}

scenario=ready; run_case 0 1 'checking Neo4j'
scenario=unauthorized; run_case 1 1 'authentication or authorization failed'
scenario=forbidden; run_case 1 1 'authentication or authorization failed'
scenario=rate_limited; run_case 1 1 'rate limited'
scenario=expired; run_case 1 1 'authentication or authorization failed'
scenario=retry; run_case 0 3 'checking Neo4j'
scenario=timeout; run_case 1 60 'connection refused'
echo 'Neo4j readiness checks passed'
