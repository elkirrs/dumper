# Neo4j integration setup

The installer installs native Neo4j Community 5.26.35, `neo4j-admin` and
Java 21 using APT on Ubuntu/Debian, including ARM64. A fresh installation
listens on localhost, with HTTP on `DB_PORT`, and takes its initial `neo4j`
password from `.env` (at least 8 characters). Set `DB_USER=neo4j`, `DB_PASS`,
`DB_PORT` and `DB_DOCKER_PORT` in `.env`.
Existing package installations keep their configuration and password;
configure them to match `.env` yourself. Existing non-package installations
require manual preparation. Readiness checks execute an authenticated query
on each instance, report progress and show the last error on timeout.
If authentication fails, set `DB_USER` and `DB_PASS` in `test/neo4j/.env`
to match the existing native instance and Docker volume. Both instances must
accept the same credentials. The installer does not reset existing passwords;
after rate limiting, wait before retrying.
The container uses the new `dumper-test-neo4jdata-v2` volume, initialized with
the current `.env` password on first use. The previous
`dumper-test-neo4jdata` volume is retained and is no longer used. Changing
`DB_PASS` later does not change the password stored in the new volume.
The `.env` file is ignored by Git; the sample password is a placeholder.
Native dumps run through `sudo -A -u neo4j` with `NEO4J_CONF=/etc/neo4j`,
so the SSH user does not need direct access to the native database files.
Container dumps run through `sudo -A docker`. The SSH user needs permission
to run these commands; the installer grants access to the dump directories
for renaming and downloading the resulting files.

Run `sh test.sh --db=neo4j --verbose`. Seeding replaces nodes with labels
`filler_data_1` through `filler_data_5` on both servers; `ROWS` is the total
number of nodes per server. Deletion fails if those nodes have relationships.
After both instances are seeded, the script automatically stops the native
`neo4j` service and the Compose `neo4j` container. Non-root SSH users need
permission to run these commands through `sudo -A`.
Each stop command has a 150-second timeout; Compose allows 120 seconds for
graceful shutdown. The script then waits up to 120 seconds for three
consecutive checks with both HTTP ports closed. Stop failures or timeouts
abort the test instead of starting an online dump.
Both instances remain stopped after the dump.

Community Edition requires an offline database for `neo4j-admin database
dump`. The container volume is retained and a temporary container reads it
for the offline dump.
