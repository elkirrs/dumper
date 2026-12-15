#!/usr/bin/env bash
set -Eeuo pipefail

if [[ ${1:-} != backup || $# -lt 2 ]]; then
	printf 'Usage: %s backup [influx backup options] /absolute/backup/path\n' "$0" >&2
	exit 2
fi

args=("$@")
path_index=$((${#args[@]} - 1))
backup_dir=${args[$path_index]}
if [[ $backup_dir != /* || $backup_dir == / || -e $backup_dir || -L $backup_dir ]]; then
	printf 'Backup destination must be an absolute path that does not exist: %s\n' "$backup_dir" >&2
	exit 1
fi
parent_dir=$(dirname "$backup_dir")
if [[ ! -d $parent_dir ]]; then
	printf 'Backup parent directory does not exist: %s\n' "$parent_dir" >&2
	exit 1
fi

attempt_dir=''
error_file=''
cleanup() {
	local status=$?
	trap - EXIT
	if [[ -n $attempt_dir ]] && ! find "$attempt_dir" -depth -delete; then
		printf 'Failed to remove the partial InfluxDB backup: %s\n' "$attempt_dir" >&2
		status=1
	fi
	if [[ -n $error_file ]] && ! rm -f -- "$error_file"; then
		printf 'Failed to remove the InfluxDB error log: %s\n' "$error_file" >&2
		status=1
	fi
	exit "$status"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
trap 'exit 129' HUP

error_file=$(mktemp "${TMPDIR:-/tmp}/dumper-influxdb-backup-error.XXXXXXXX")
for attempt in 1 2 3; do
	attempt_dir=$(mktemp -d "$parent_dir/.dumper-influxdb-backup.XXXXXXXX")
	args[$path_index]=$attempt_dir
	printf 'InfluxDB backup attempt %s/3\n' "$attempt" >&2
	status=0
	influx "${args[@]}" 2>"$error_file" || status=$?
	cat "$error_file" >&2
	if [[ $status -eq 0 ]]; then
		mv -T -- "$attempt_dir" "$backup_dir"
		attempt_dir=''
		exit 0
	fi
	if [[ $attempt -eq 3 ]] ||
		! grep -Fq 'failed to download snapshot of shard' "$error_file" ||
		! grep -Fq '500 Internal Server Error' "$error_file"; then
		exit "$status"
	fi
	if ! find "$attempt_dir" -depth -delete; then
		printf 'Failed to remove the partial InfluxDB backup: %s\n' "$attempt_dir" >&2
		exit 1
	fi
	attempt_dir=''
	printf 'InfluxDB snapshot returned HTTP 500; retrying in 10 seconds.\n' >&2
	sleep 10
done
