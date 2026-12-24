# ScyllaDB fixture

This prepares one native ScyllaDB 2026.4 instance and one Docker instance.
The fixture includes `dumper.yml` and can be selected with
`sh test.sh --db=scylladb`. Backup integration requires the dumper driver and
matching configuration.

Use only a dedicated disposable Ubuntu 22.04, 24.04 or 26.04 VM. The
installer changes APT repositories, installs packages and Docker, enables
services, and changes ScyllaDB configuration. Both instances use developer
mode and are for local testing only. Allow at least 2 GB of RAM per instance
plus memory for the OS, and sufficient disk space for the data. Neither
instance is configured for production or public access.

The installer refuses unrelated native ScyllaDB installations and occupied
ports on a fresh install. It can reuse a previously completed fixture if its
configuration and marker still match. If an earlier fixture install was
interrupted before creating its marker, set `SCYLLA_ADOPT_EXISTING=1` in its
`.env` to reuse it; this also checks the expected configuration and ports.
Use that option only for an installation created by this fixture. It does not
repair arbitrary partial installations or roll back packages. The Docker
data directory persists after a stop and must not contain valuable data.
Native ScyllaDB also uses ports 10000, 17000 and 19042; these must be free.
Port 17000 is used for inter-node traffic instead of the default 7000 to
avoid conflicts with Cassandra.
The native Cassandra and ScyllaDB packages still conflict over
`/usr/bin/nodetool`; install them on separate VMs.

Docker stores its data in `/tmp/scylla-data` by default. To use another
absolute path, set `SCYLLA_DOCKER_DATA_DIR` in the fixture `.env`. The
installer determines the container's UID and GID from the image and changes
the ownership of an empty root-owned data directory if necessary. It refuses
to change ownership of nonempty directories or directories owned by another
user. It does not recursively change existing data.

If native ScyllaDB fails to start, inspect its logs on the VM:
`sudo -A journalctl -u scylla-server -n 60 --no-pager`.
If the Docker instance fails to start, the installer prints its last 100 log
lines. For an existing installation, inspect them on the VM with:
`sudo -A docker logs --tail 100 dumper-test-scylladb-scylladb-1`.

On the VM, from the repository root:

```bash
mkdir -p /tmp/dumper-scylladb-fixture
cp test/scylladb/{install.sh,seed.py,compose.yaml} /tmp/dumper-scylladb-fixture/
cp test/{common.sh,docker.sh} /tmp/dumper-scylladb-fixture/
cd /tmp/dumper-scylladb-fixture
printf 'DB_NAME=scylladb_test\nDB_PORT=9043\nDB_DOCKER_PORT=9142\nROWS=150000\n' > .env
# Choose different free ports if necessary.
sudo -A bash install.sh
set -a; source .env; set +a
python3 seed.py
```

Seeding creates the keyspace specified by `DB_NAME` (normally `scylladb_test`)
and **truncates** `filler_data_1` through `filler_data_5` in that keyspace on
both instances before inserting `ROWS` rows per instance. `DB_NAME` must start
with a lowercase letter and contain only lowercase letters, digits and
underscores (up to 192 characters).
The native instance must have the fixture marker and expected cluster name;
the Docker instance is accessed through this Compose project. Compose publishes
the Docker port on the VM's network interfaces; protect it with a firewall.
Run the scripts only with disposable data.

To stop the container without removing its data:

```bash
sudo -A docker compose --env-file .env -f compose.yaml stop
```
