#!/usr/bin/env bash
SCRIPT_DIR=$(cd "$(dirname "$0")" && pwd)
source "$SCRIPT_DIR/common.sh"

if [[ -z ${DB_NAME:-} || -z ${DB_USER:-} || -z ${DB_PASS:-} || -z ${DB_PORT:-} ]]; then
	echo 'DB_NAME, DB_USER, DB_PASS and DB_PORT must not be empty' >&2
	exit 1
fi

if ! installed mongodb-org; then
	mongo_codename=$(os_codename)
	if [[ $mongo_codename == resolute ]]; then
		mongo_codename=noble
		log 'MongoDB 8.0: using Ubuntu 24.04 (noble) packages on Ubuntu 26.04 for tests; this OS combination is not officially supported'
	fi
	if ! command -v curl >/dev/null || ! command -v gpg >/dev/null; then
		apt_update
		apt_install curl ca-certificates gnupg
	fi
	apt_repo mongodb-org-8.0 https://pgp.mongodb.com/server-8.0.asc \
		"https://repo.mongodb.org/apt/ubuntu $mongo_codename/mongodb-org/8.0 multiverse"
	apt_update
	apt_install mongodb-org
fi
systemctl enable --now mongod
wait_for mongosh --quiet --host 127.0.0.1 --port "$DB_PORT" --eval 'db.runCommand({ping: 1}).ok'

log "ensuring MongoDB user $DB_USER for database $DB_NAME"
DB_NAME="$DB_NAME" DB_USER="$DB_USER" DB_PASS="$DB_PASS" \
	mongosh --quiet --host 127.0.0.1 --port "$DB_PORT" --file /dev/stdin <<'JS'
try {
    const admin = db.getSiblingDB("admin");
    let authenticated = false;
    try {
        const result = admin.auth(process.env.DB_USER, process.env.DB_PASS);
        authenticated = result.ok === 1;
    } catch (error) {
        authenticated = false;
    }

    if (!authenticated) {
        const options = admin.runCommand({getCmdLineOpts: 1});
        if (!options.ok) throw new Error("Cannot inspect MongoDB authorization settings");
        if (options.parsed?.security?.authorization === "enabled") {
            throw new Error("MongoDB authorization is enabled; configure the existing user before running this script");
        }
        if (admin.getUser(process.env.DB_USER)) {
            throw new Error("The existing MongoDB user could not be authenticated; check DB_PASS");
        }
        admin.createUser({
            user: process.env.DB_USER,
            pwd: process.env.DB_PASS,
            roles: [{role: "readWrite", db: process.env.DB_NAME}]
        });
        const result = admin.auth(process.env.DB_USER, process.env.DB_PASS);
        if (!result.ok) throw new Error("The MongoDB user could not be authenticated");
    }
} catch (error) {
    console.error(error.message);
    quit(1);
}
JS
log 'MongoDB is ready'

bash "$SCRIPT_DIR/docker.sh"
log 'starting MongoDB container'
docker compose --env-file "$SCRIPT_DIR/.env" -f "$SCRIPT_DIR/compose.yaml" up -d --wait
log 'MongoDB container is ready'
