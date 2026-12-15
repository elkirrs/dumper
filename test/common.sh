set -Eeuo pipefail

source "$(dirname "${BASH_SOURCE[0]}")/.env"
export DEBIAN_FRONTEND=noninteractive
cd /tmp

log() { printf -- '-> %s\n' "$*"; }
installed() { dpkg -s "$1" >/dev/null 2>&1; }
apt_update() { log 'apt-get update'; apt-get update -q >/dev/null; }
apt_install() { log "apt-get install $*"; apt-get install -yq -o=Dpkg::Use-Pty=0 "$@" >/dev/null; }
apt_repo() {
	local name=$1 key_url=$2 source=$3
	log "adding apt repository $name"
	curl -fsSL "$key_url" | gpg --dearmor --yes -o "/usr/share/keyrings/$name.gpg"
	echo "deb [arch=$(dpkg --print-architecture) signed-by=/usr/share/keyrings/$name.gpg] $source" \
		> "/etc/apt/sources.list.d/$name.list"
}
wait_for() {
	for _ in $(seq 60); do "$@" >/dev/null 2>&1 && return; sleep 2; done
	echo "Timeout waiting for: $1" >&2
	return 1
}
os_codename() { . /etc/os-release && echo "$VERSION_CODENAME"; }
os_version() { . /etc/os-release && echo "$VERSION_ID"; }
