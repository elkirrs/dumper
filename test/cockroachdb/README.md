# CockroachDB integration fixture

This fixture prepares two disposable single-node CockroachDB v25.4.23 clusters:
one native systemd service and one Docker container. Both are insecure test
clusters. SQL and HTTP ports are bound to the VM's localhost only. Use a
dedicated disposable VM; seeding replaces the contents of
`dumper_test.public.filler_data_1` through `filler_data_5`.
The container starts the CockroachDB executable directly because the image's
entrypoint wrapper rejects the listen address needed for Docker port mapping.

1. Prepare the root `.env` and `test/conf.yml` as described in
   [the integration test guide](../README.md).
2. Create `.env` in this directory with `DB_NAME=dumper_test`, `DB_PORT`,
   `DB_DOCKER_PORT`, `HTTP_PORT`, `HTTP_DOCKER_PORT`, and optionally `ROWS`.
   The four ports must be distinct. The installer automatically selects the
   SSH user's numeric UID and primary GID for the container, overriding any
   `COCKROACH_UID` or `COCKROACH_GID` values in `.env`.
3. Keep the ports in `dumper.yml` in sync with `.env`.
4. Once a CockroachDB driver is implemented and its settings are added to
   `dumper.yml`, run `sh test.sh --db=cockroachdb --verbose`.

The existing dumper does **not** yet have a CockroachDB driver. The
`dumper.yml` entries are placeholders for that future driver; the full
integration run cannot succeed until the driver and its options are added.
This fixture does not currently verify backup restoration.

The installer downloads the official Linux binary and verifies a pinned
SHA-256 checksum. It supports amd64 and arm64 and keeps the executable under
`/opt/dumper-test-cockroachdb-v25.4.23`. Data and external I/O directories are
under `/var/lib/dumper-test-cockroachdb`; the Docker external I/O directory is
mounted at `/cockroach/extern` inside the container. The native service uses
`native-extern`. The installer refuses a different existing service
configuration or test directories owned by another user. If an earlier
installation contains files not owned by root, the installer downloads and
verifies a fresh copy and moves the previous installation into a private
`/opt/dumper-test-cockroachdb-previous.*` directory. It will not replace
the installation while its test service is running.

The runner stops the container but leaves the native service, binary, and
both instances' data on the VM. They are not intended for production.
When starting Compose manually, set `COCKROACH_UID` and `COCKROACH_GID` to
that SSH user's numeric UID and primary GID; otherwise Compose uses the
unprivileged fallback `65534:65534`, which cannot write the test directories.
