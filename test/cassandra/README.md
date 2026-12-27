# Cassandra integration setup

The installer installs native Cassandra 5.0 from the Apache APT repository
with Java 17, Python 3, `cqlsh` and `nodetool` if Cassandra is not installed.
Existing installations and their configuration are not upgraded or rewritten.
Use a separate disposable VM from native ScyllaDB: both packages own
`/usr/bin/nodetool`, even when the ScyllaDB service is stopped. The installer
checks for the conflicting package before using APT. A previous failed
installation can leave Cassandra partially installed; inspect and repair that
package state separately before using APT again.

Readiness checks and seeding use `cqlsh` from the Cassandra 5.0 Docker image
with host networking on Linux. This avoids incompatibility with the host's
Python version (for example Python 3.14); the system Python is not replaced.
The examples expect
unauthenticated localhost CQL and local JMX. Docker calls during seeding use
`sudo -A` for non-root users; the container snapshot command also uses
`sudo -A`. Configure passwordless sudo or a working remote `SUDO_ASKPASS`.
The installer grants the SSH user ACL access to write archives in each data
directory and read the `dumper_test` keyspace and its future snapshot files,
without changing file ownership. Native data uses `/var/lib/cassandra/data`;
container data is accessed on the host at `/tmp/dumper-cassandra-container`.
These paths in `dumper.yml` must match the actual data directories.

The installer creates `/tmp/dumper-cassandra-container` with access for the
container Cassandra user and SSH user if the directory does not exist.
Existing container directories must already allow the Cassandra container user
to write. Do not reuse
data from a different Cassandra major version without a supported migration.
Configure ports in `.env` and
`dumper.yml`; `.env` is ignored by Git. Run `sh test.sh --db=cassandra`.

Seeding truncates the five `dumper_test.filler_data_N` tables on both servers.
`ROWS` is the total number of rows per server. Seeding is not transactional.
Snapshot archives are written inside the respective Cassandra data directories.
Archives include only files from the current snapshot tag. When `inc_tables`
is configured, only the listed tables are included; older snapshots are excluded.
The file list is NUL-separated to preserve special filenames and avoid command
argument limits. Bash process substitution (`--files-from <(cd ... && find ...)`)
changes directory only for discovery. Both `tar` and `find` exit statuses are
checked before snapshot cleanup. A discovery failure can leave a partial archive;
do not use that archive. The remote shell must support Bash process substitution.
