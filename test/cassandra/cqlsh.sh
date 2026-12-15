#!/usr/bin/env bash
set -Eeuo pipefail

docker_command=(docker)
if (( EUID != 0 )); then
	docker_command=(sudo -A docker)
fi

exec "${docker_command[@]}" run --rm -i --network host --entrypoint cqlsh cassandra:5.0 "$@"
