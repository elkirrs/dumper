# InfluxDB 2.x integration setup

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

Both dump configurations use `backup.sh` to retry shard snapshot HTTP 500
failures, including the server-side `snapshots disabled` condition. There
are at most three attempts, with a 10-second pause between attempts.
Each attempt writes to a separate temporary directory; only a successful
backup is moved to the final path. Partial copies are removed on failure.
Other errors fail immediately, and a third failed attempt fails the test.
The existing dumper command generator is unchanged.

Seeding deletes points dated from 1970 through 2100 and writes replacement
points in the five `filler_data_N` measurements in the configured bucket on
both instances. `ROWS` is the total number of points per instance. The
operation is not transactional.
