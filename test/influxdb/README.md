# InfluxDB integration setup

The installer installs native InfluxDB 2.7.12 and its `influx` CLI from the
official InfluxData APT repository on Ubuntu/Debian (including ARM64).
A fresh native installation listens on `127.0.0.1:DB_PORT`.
Set `DB_USER`, `DB_PASS` (at least 8 characters), `DB_ORG`, `DB_BUCKET`,
`DB_TOKEN`, `DB_PORT` and `DB_DOCKER_PORT` in `.env`, keeping `dumper.yml`
consistent. An uninitialized native instance is set up using these values.
Existing InfluxDB 2.x package installations keep their configuration and
credentials; their port must already match `.env`. Other installations
require manual preparation.

The `.env` file is ignored by Git; the token and password are placeholders.
Run `sh test.sh --db=influxdb --verbose`. Readiness checks report progress and
the last connection error on timeout. Credentials and bucket availability
are checked on both instances before seeding. Existing Docker volumes retain
their initial credentials and data; changing `.env` does not reset them.
After readiness checks, the installer prints the version and host port of
each native and Docker instance.
The Docker backup command runs as the SSH user's numeric UID and GID, so
the host can read its files in the shared `/tmp/dumps` directory. That user
must have write access to this directory.

The installer also installs InfluxDB 3 Core 3.11.11 natively and starts a
separate Docker instance. Their host ports are `DB3_PORT` (default 8181) and
`DB3_DOCKER_PORT` (default 8182); all four InfluxDB ports must differ. Native
data uses the package's `/var/lib/influxdb3/data` directory; Docker uses a
separate persistent volume. Existing native InfluxDB 3 installations keep
their configuration and data, and must already permit unauthenticated `/ping`
on the configured port. Other existing InfluxDB 3 installations require manual
preparation.

The fresh native instance listens on localhost, and Docker publishes its port
on localhost. Only the health and ping endpoints are configured without
authorization; other endpoints retain InfluxDB 3's default authorization.
The seeder creates the first admin token on each fresh test-managed instance
and saves it under `~/.local/state/dumper/influxdb3/` on the server, with
access restricted to the SSH user. Subsequent runs reuse these tokens even
when the test `.env` is copied again. Alternatively, set `DB3_TOKEN` and
`DB3_DOCKER_TOKEN` in `test/influxdb/.env` to existing admin tokens; these
take precedence over saved tokens. The `example-local-token` placeholder is
not an InfluxDB 3 token and is treated as unset.

Existing tokens are never reset. If an instance already has an admin token
but its token is unavailable, supply it in `.env`; an existing native
instance not installed by this test also requires an explicit token.
Protect the state directory from deletion: InfluxDB returns each generated
token only once. Docker peers can reach the container before its first
admin token is created, so do not expose the test network to untrusted users.

Seeding deletes InfluxDB 2 points dated from 1970 through 2100 and writes
replacement points in the five `filler_data_N` measurements in the
configured bucket on both instances. For InfluxDB 3, it creates the dedicated
database `dumper-test-v3` on both instances. If that database already exists,
it is deleted permanently and recreated, including all its data and resources.
Do not use it for other purposes. `ROWS` is the total number of points per
instance. Seeding is not transactional; an error can leave partial data.
Dump configurations cover native, encrypted native, and Docker instances of
both versions. The InfluxDB 3 configurations use the package's default
`primary-node` and the Docker instance's `dumper-test` node. Existing native
installations with different data directories or node IDs require matching
changes in `dumper.yml`.

The InfluxDB 3 dump generator supports Core (`version: v3.x.core`, `node_id`)
and Enterprise's manual backup for the Parquet engine (`version: 3.x`).
It does not support the upgraded Enterprise storage engine.
Enterprise requires `cluster_id`, `compactor_node`, and,
for additional nodes, `data_nodes` in `options`, with all paths on the same
accessible filesystem. The archive includes license files when present and
must be protected accordingly. Data directories must be readable by the SSH
user (or container user for Docker).

Core backups copy `snapshots`, `dbs`, `wal`, and `catalog` in that order, plus
the legacy checkpoint when present. The archive contains these directories
inside its top-level backup directory. Follow the
[Core restore instructions](https://docs.influxdata.com/influxdb3/core/admin/backup-restore/#manual-restore-process)
and use that directory as `BACKUP_DIR`. Back up during downtime or low load:
recovery reaches the latest included snapshot and may not include later writes.
