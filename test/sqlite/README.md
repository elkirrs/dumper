# SQLite integration setup

Run `sh test.sh db=sqlite` on the Ubuntu machine configured in `test/conf.yml`.
SQLite is file-based: one database is native and the other is a file shared
with a container. Both files are seeded on the host. The `.env` file is ignored
by Git; create it with `ROWS=150000` if it is missing.

Seeding replaces the rows in `filler_data_1` through `filler_data_5` in both
files. `ROWS` is the total number of rows per file. Database files are placed
in the test directory on the remote machine and removed when that newly
created directory is cleaned up.
