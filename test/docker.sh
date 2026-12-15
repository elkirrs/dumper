#!/usr/bin/env bash
source "$(dirname "$0")/common.sh"

if ! command -v docker >/dev/null; then
	if ! command -v curl >/dev/null; then
		apt_update
		apt_install curl ca-certificates
	fi
	log 'installing Docker Engine (get.docker.com)'
	curl -fsSL https://get.docker.com | sh >/dev/null
fi
if ! docker compose version >/dev/null 2>&1; then
	log 'installing Docker Compose'
	apt_update
	if apt-cache show docker-compose-plugin >/dev/null 2>&1; then
		apt_install docker-compose-plugin
	elif apt-cache show docker-compose-v2 >/dev/null 2>&1; then
		apt_install docker-compose-v2
	else
		if ! command -v curl >/dev/null || ! command -v gpg >/dev/null; then
			apt_install curl ca-certificates gnupg
		fi
		apt_repo docker https://download.docker.com/linux/ubuntu/gpg \
			"https://download.docker.com/linux/ubuntu $(os_codename) stable"
		apt_update
		apt_install docker-compose-plugin
	fi
fi
systemctl enable --now docker
[[ -z ${SSH_USER:-} || $SSH_USER == root ]] || usermod -aG docker "$SSH_USER"
log "$(docker --version)"
log "$(docker compose version)"
