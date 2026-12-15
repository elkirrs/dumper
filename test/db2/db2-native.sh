#!/usr/bin/env bash
set -Eeo pipefail
source /home/db2inst1/sqllib/db2profile
set -u
exec db2 "$@"
