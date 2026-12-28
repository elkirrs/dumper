# IBM Db2 integration setup

The container uses privileged mode. Read the IBM Db2 Community license and set
`LICENSE=accept` in `.env` before running it. The `.env` file is ignored by Git;
the sample password is a placeholder. Db2's supported host architecture and
system requirements apply.

Install native Db2 with its instance profile at `/home/db2inst1/sqllib/db2profile`
and create database `DUMPER` beforehand. The SSH user needs permission to use
that instance and Docker. Create `/tmp/dumper-db2-native` and
`/tmp/dumper-db2-container` with read/write access for the SSH user and the
corresponding native or container Db2 instance user. The container backup path
is mounted at the same path inside the container.

The installer checks the instance with `db2gcf`, starts it if stopped, and
verifies a connection to `DB_NAME` before starting the container.

Run `sh test.sh --db=db2`. Seeding replaces the rows in five `FILLER_DATA_N`
tables in both databases. `ROWS` is the total per database. Db2 offline backup
requires all other connections to be closed. The Docker volume is retained.
