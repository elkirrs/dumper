# Integration tests

The root-level [`test.sh`](../test.sh) builds dumper locally and exercises
database backups over SSH against a prepared virtual machine (VM). For most
databases it installs or uses a native server and starts a second instance
with Docker Compose. SQLite uses two files; DynamoDB uses DynamoDB Local,
not AWS.

> **Use a dedicated disposable VM and test data.** The scripts install
> packages, change services and configuration, create users and databases,
> and replace test data. Some services run without authentication on localhost.
> Do not expose them publicly or use a production host.
>
> When the script exits, including after an error, it deletes **all contents**
> of the local `dumps/test` directory, including old dumps and logs. Do not
> keep valuable files there. Cleanup also removes `DUMP_DIR/<database>` after
> a successful database run. A forced termination cannot run exit cleanup.

## Requirements

### Local machine

- Go 1.24.6 or newer, `make`, Bash, SSH, `tar`, `find`, and standard shell
  utilities. `make build` builds `./dumper`.
- SSH access to the VM using a key, or `sshpass` for password authentication.
- A root-level `.env` and the fixture configuration files described below.
- Enough local and VM disk space for the data, snapshots, dumps and Docker
  images. Seed scripts default to `ROWS=150000` per instance if unset; the
  checked-in fixture examples use `ROWS=1500`. Native and container instances
  are seeded separately, and payload sizes vary by fixture.

### Virtual machine

- A running Ubuntu 26 VM with SSH, `systemd`, APT, Python 3 and internet access
  to the relevant package repositories and image registries. Configure SSH
  forwarding if the VM cannot be reached directly; for example, OrbStack may
  expose SSH on a host port.
- Root access, or an SSH user able to run the required commands with `sudo -A`.
  For unattended use, configure suitable sudo permissions; otherwise the
  remote environment must provide a working `SUDO_ASKPASS`. Some dump and
  seed commands also use sudo, not just installation.
- Docker Engine and Compose are needed on the VM. The shared installer tries
  to install them if missing and enables the Docker service. Review
  [`docker.sh`](./docker.sh) before running.
- ARM64 has been used with this setup, but not every database supports it.
  Firebird's container is amd64 and needs working amd64 emulation; MSSQL
  explicitly requires amd64; native Db2 needs an IBM-supported host and is
  not available on the current ARM64 setup. See the database notes below.
  The MongoDB 8.0 installer uses Ubuntu 24.04 (`noble`) packages on Ubuntu
  26.04 (`resolute`); this OS/package combination is not officially
  supported.
- Elasticsearch and OpenSearch have host virtual-memory requirements. Allocate
  enough RAM and disk for the selected services; installing the full default
  set on one small VM may exhaust its resources.

The VM must already exist and be reachable. The script does not create it.

## Configuration

### 1. SSH settings for the test runner

Create the root `.env` from [`.env.example`](../.env.example), then set
`SERVER_HOST`, `SERVER_PORT`, `SERVER_USER`, and either `SSH_KEY` or
`SSH_PASSWORD`. Host and port must be reachable **from the local machine**.
The runner uses `sshpass` when `SSH_PASSWORD` is nonempty; otherwise it uses
the specified key in batch mode. `SSH_PASSPHRASE` is read by the runner but
is not passed to its SSH command; use an appropriate SSH agent for an
encrypted key. `DUMP_DIR` controls the runner's log path and per-database
cleanup path; it does not change dumper's storage settings.

`.env` files can contain secrets and are ignored by Git. Do not commit or
paste credentials into logs, issues or documentation.

### 2. Dumper configuration

Prepare [`conf.yml`](./conf.yml) using [`conf.yml.example`](./conf.yml.example)
as a starting point, and edit its values for your machine. In particular,
`servers.srv` and `settings.ssh` must independently describe the same
reachable VM and authentication as the runner's root `.env`. They are not
automatically populated from that file. Replace any machine-specific paths,
hosts and users in the example. Use a valid SSH key or authentication method
for dumper itself.

The script concatenates `test/conf.yml` and `test/<database>/dumper.yml` into
a temporary local configuration and invokes `./dumper --all`. Do not repeat
top-level keys between those files. Review `settings.dir_remote`,
`settings.dir_dump`, `settings.dir_archived`, and `storages.local.dir`.
The fixed `dumps/test` exit cleanup is independent of `DUMP_DIR` and of
these YAML paths. Custom paths may therefore leave files elsewhere; never
point them at valuable data.

### 3. Database fixtures

Each selected `test/<database>/` directory has an `.env.example`,
`install.sh`, `seed.py`, and `dumper.yml`; most also have `compose.yaml`.
Copy `.env.example` to `.env` locally if you want to customize its values;
local `.env` files are ignored by Git. When copying the fixture, the runner
uses `.env` if present; otherwise it renames `.env.example` to `.env` on the
VM. Existing remote `.env` files are preserved when no local `.env` is copied.
Inspect each fixture's installer, seed script and Compose file for its
required variables.
Common variables are:

| Variable | Purpose |
| --- | --- |
| `DB_NAME`, `DB_USER`, `DB_PASS` | Test database and credentials, where used |
| `DB_PORT`, `DB_DOCKER_PORT` | Native and container ports, where used; normally distinct |
| `ROWS` | Total test rows/documents/points/nodes per instance, divided among five test datasets |
| `DB_ORG`, `DB_BUCKET`, `DB_TOKEN` | InfluxDB organization, bucket and token |
| `LICENSE`, `ACCEPT_EULA` | Explicit license acceptance for Db2 or MSSQL |

SQLite only needs `ROWS`. The PostgreSQL installer currently creates the
native role `myuser` and database `mydb`; configure the fixture accordingly.
Database names, credentials, ports and paths in each `dumper.yml` must match
the fixture `.env` and the actual services. They are **not** interpolated
from `.env` into YAML. Existing services and Docker volumes may retain old
credentials even when `.env` changes.

[ScyllaDB](./scylladb/README.md) currently provides only a standalone
fixture. Its dumper driver and integration through `test.sh` are not yet
available.

## Running

Run commands from the repository root:

```bash
# Default database list
sh test.sh

# One database, with live command output
sh test.sh --db=psql --verbose

# A custom ordered list of databases
DBS="mysql mongo redis" sh test.sh --verbose
```

`--db=<name>` selects one fixture and overrides `DBS`; `--verbose` streams
command output. Without it, output is buffered and shown when a command
fails. `db=<name>` without the leading `--` is not accepted. The default list
is `psql mysql mongo redis cassandra dynamodb elastic firebird influxdb neo4j
opensearch sqlite`. `mariadb`, `mssql`, and `db2` must be selected explicitly
with `--db` or `DBS`.

The stages are: connect, build, then for each database copy files, install,
seed, create dumps and stop containers. A final message is printed only if
all selected runs finish successfully. Progress numbering is sequential across
the run. Successful dump creation checks the configured commands; it is not a
restore or full data-integrity test.

For native server fixtures, the installer reuses a compatible existing
installation, starts its service if necessary, and checks that the database
responds before seeding. Failed starts, unavailable endpoints and incompatible
credentials stop the run. SQLite uses files instead of a native server. Db2
requires a preinstalled instance and database.

## Database-specific notes

- **MySQL / MariaDB:** native server packages conflict; use separate VMs.
  Both normally use port 3306, and the installer checks that the actual native
  port matches `.env`.
- **PostgreSQL:** the container uses PostgreSQL 18 and a separate retained
  `postgresdata18` volume. The previous `postgresdata` volume remains intact;
  its PostgreSQL 16 data is not automatically migrated into the new volume.
- **MongoDB:** users are created in the `admin` authentication database;
  configured dump entries need the appropriate `auth_source`. The fixture
  does not configure TLS.
- **CockroachDB:** see [CockroachDB setup](./cockroachdb/README.md). The
  fixture is preparatory: its dumper integration requires a future driver.
- **DynamoDB:** the Docker image is built locally with AWS CLI for container
  dumps. Seeding deletes and recreates only `filler_data_1` through
  `filler_data_5`, losing their previous data, indexes and settings.
- **Cassandra:** see [Cassandra setup](./cassandra/README.md) for Docker-based
  `cqlsh`, sudo and data-directory ACL requirements. Native Cassandra and
  ScyllaDB packages conflict over `/usr/bin/nodetool`; run their fixtures on
  separate VMs. The default database list includes both, so use `--db` or
  `DBS` to select the fixtures appropriate for each VM.
- **Elasticsearch / OpenSearch:** seeding deletes and recreates the five
  test indices. See [Elasticsearch](./elastic/README.md) and
  [OpenSearch](./opensearch/README.md) for snapshot paths and permissions.
  Use a snapshot name template without `/` or `..`.
- **Firebird:** see [Firebird setup](./firebird/README.md) for the SYSDBA
  account and amd64 container requirement.
- **InfluxDB:** see [InfluxDB setup](./influxdb/README.md) for organization,
  token and bounded snapshot retries. Seeding deletes the configured time
  range of the five test measurements.
- **Neo4j:** the Community dump is offline. The seed script automatically
  stops the native service and container before the dump; both remain stopped.
  See [Neo4j setup](./neo4j/README.md) for sudo and access requirements.
- **SQLite:** see [SQLite setup](./sqlite/README.md) for the two database files.
- **MSSQL:** select it explicitly on an amd64 VM; read the Microsoft license
  before setting `ACCEPT_EULA=Y`. The installer requires `sqlpackage` at
  `/opt/sqlpackage/sqlpackage` and access to Microsoft packages compatible
  with the VM.
- **Db2:** select it explicitly; read the IBM license before setting
  `LICENSE=accept`. It requires an existing native instance and database,
  writable backup paths, and a privileged Docker container. See
  [Db2 setup](./db2/README.md).

For remaining fixture-specific restrictions, read its `install.sh`,
`seed.py`, and any README before running. Some individual READMEs contain
older command examples; use `--db=<name>` as shown above.

## Cleanup and troubleshooting

- Compose services are stopped after each successful database run and also
  attempted during exit cleanup on failures. Docker volumes, native services,
  packages, users and data are generally retained. SQLite files can be removed
  with a newly created remote fixture directory.
- The copied `/tmp/dumper-test/<database>` directory is deleted on exit only
  if this run created it. Pre-existing directories are retained. If stopping a
  container fails, the directory is retained for a retry.
- `dumps/test` is cleaned at exit even after a failure, so copy any diagnostics
  you need before exit or capture console output externally. Temporary merged
  configuration and buffered output are also removed.
- Use `--verbose` for progress and the original command error. For service
  failures inspect the relevant VM service journal, for example
  `sudo -A journalctl -u influxdb --no-pager -n 100`, and Docker Compose logs.
  Remove credentials and tokens before sharing logs.
- If SSH connects but dumper does not, check both independent SSH
  configurations. If authentication fails, compare the fixture `.env`,
  `dumper.yml`, existing native credentials and retained Docker volume.
- Unit tests are separate from this integration workflow: `make test` runs
  the Go test packages listed in the [Makefile](../Makefile).
  Run `bash test/common_test.sh` for the shared installer checks.
