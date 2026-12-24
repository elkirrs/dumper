# OpenSearch integration setup

The installer installs native OpenSearch 2.17.1 from the official OpenSearch
APT repository on Ubuntu/Debian, including ARM64, matching the Docker version.
A fresh installation listens on `127.0.0.1:DB_PORT`, uses a 512 MB JVM heap,
and enables filesystem snapshots under `/tmp/dumper-opensearch-native`.
The 2.17.1 package's demo installer receives a randomly generated temporary
admin password. The test configuration then disables the Security plugin
for this localhost-only service; do not expose it to other hosts.
An interrupted 2.17.1 installation in the unpacked or half-configured state
is completed on the next run and receives the same test configuration.
Fully installed packages keep their configuration. Configure their
HTTP port, unauthenticated access and `path.repo` to match this setup yourself.

Configure ports in `.env` and `dumper.yml`, then run
`sh test.sh --db=opensearch --verbose`. The `.env` file is ignored by Git.
Readiness checks use timeouts, report progress and show the last connection
error on failure.

The script creates dedicated snapshot directories if they do not exist and
sets access and default ACLs for the SSH user even on existing directories.
Existing snapshot subdirectories are not modified; inspect their permissions
before cleaning up remnants of earlier failed runs. Ensure OpenSearch and
container UID 1000 can access the appropriate directories. Docker data volumes
are retained.
The host must meet OpenSearch's virtual memory requirements.
Use a `settings.template` without path separators or `..`; the existing dump
generator removes the generated snapshot directory after archiving.

Seeding deletes and recreates the five `filler_data_N` indices on both servers.
`ROWS` is the total number of documents per server. Never point this setup at
an instance containing data you need.
