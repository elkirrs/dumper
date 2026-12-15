# Firebird integration setup

The installer installs native Firebird 4.0 and its client tools from the
Ubuntu/Debian repositories and creates `/var/lib/firebird/data/dumper.fdb`
if it is missing. The native server is bound to `127.0.0.1` on `DB_PORT`.
Set `DB_USER=SYSDBA` and the password and ports in `.env`, keeping
`dumper.yml` consistent. On a fresh installation the SYSDBA password is
taken from `.env`. Existing Firebird 4.0 configuration and passwords are
not changed; configure their password and port to match `.env` yourself.
Other existing Firebird installations require manual setup.
The `.env` file is ignored by Git; the sample password is a placeholder.
Run `sh test.sh db=firebird --verbose`. Readiness checks have timeouts and
report progress and the last connection error on failure.

The container uses `firebirdsql/firebird:4.0.7` for `linux/amd64`.
ARM64 hosts require working amd64 emulation in the Docker VM.
The container creates its own database at the same path inside its volume.
The Docker volume is retained. Seeding replaces all rows in `filler_data_1`
through `filler_data_5` in both databases. `ROWS` is the total per database.
