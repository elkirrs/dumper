# Elasticsearch integration setup

If Elasticsearch is not installed, the installer installs version 8.17.0 from
Elastic's APT repository, matching the Docker image. The new native service
uses a 512 MiB heap, binds to localhost, disables authentication for this test
setup, and allows `/tmp/dumper-elastic-native` as a snapshot repository.
Existing installations are not upgraded or reconfigured; configure their
`path.repo` and localhost HTTP access beforehand.
For the localhost-only test cluster created by this installer, rerunning also
adds missing explicit HTTP and transport SSL disable flags. This avoids
conflicts with secure passwords added to the keystore by package installation;
the keystore and certificates are preserved.
Configure ports in `.env` and `dumper.yml`, then run
`sh test.sh db=elastic`. The `.env` file is ignored by Git.

The script creates dedicated snapshot directories if they do not exist; if
they already exist, ensure Elasticsearch, the container UID 1000 and the SSH
user can access the appropriate directories. Docker data volumes are retained.
The host must meet Elasticsearch's virtual memory requirements.
Use a `settings.template` without path separators or `..`; the existing dump
generator removes the generated snapshot directory after archiving.

Seeding deletes and recreates the five `filler_data_N` indices on both servers.
`ROWS` is the total number of documents per server. Never point this setup at
an instance containing data you need.
