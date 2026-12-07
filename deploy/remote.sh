#!/usr/bin/env bash
set -euo pipefail

root=/opt/go-adventures
install -d -m 755 "$root" "$root/releases"
cd "$root"
exec 9>.deploy-lock
flock 9

install_docker() {
  if docker compose version >/dev/null 2>&1; then return; fi
  . /etc/os-release
  if [[ "$ID" != ubuntu ]]; then
    echo "Install Docker Engine and its Compose plugin, or use an Ubuntu server." >&2
    exit 1
  fi
  apt-get update
  apt-get install -y ca-certificates curl
  install -m 0755 -d /etc/apt/keyrings
  curl -fsSL https://download.docker.com/linux/ubuntu/gpg -o /etc/apt/keyrings/docker.asc
  chmod a+r /etc/apt/keyrings/docker.asc
  cat >/etc/apt/sources.list.d/docker.sources <<SOURCES
Types: deb
URIs: https://download.docker.com/linux/ubuntu
Suites: ${UBUNTU_CODENAME:-$VERSION_CODENAME}
Components: stable
Architectures: $(dpkg --print-architecture)
Signed-By: /etc/apt/keyrings/docker.asc
SOURCES
  apt-get update
  apt-get install -y docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin
  systemctl enable --now docker
}

compose() {
  local release=$1
  shift
  docker compose -p go-adventures --env-file "$release/settings.env" -f "$release/compose.yaml" "$@"
}

activate() {
  compose "$1" up -d --wait --wait-timeout 90 --remove-orphans || return
  if grep -qx 'COMPOSE_PROFILES=' "$1/settings.env"; then
    compose "$1" --profile assistant stop ollama
  fi
}

command=$1
current=$(readlink current || true)
case "$command" in
  release)
    release="releases/$2"
    tar -xf - -C "$release"
    install_docker
    install -d -o 10001 -g 10001 -m 700 "$root/data"
    printf 'RELEASE=%s\nDOMAIN=%s\nCOMPOSE_PROFILES=%s\n' "$2" "$3" "$4" > "$release/settings.env"
    docker build -t "go-adventures:$2" "$release"
    if ! activate "$release"; then
      compose "$release" logs --tail 30 >&2 || true
      if [[ -n "$current" ]]; then
        echo "Restoring the previous working release." >&2
        activate "$current"
      else
        compose "$release" down
      fi
      exit 1
    fi
    if [[ -n "$current" ]]; then ln -sfn "$current" previous; fi
    ln -sfn "$release" current
    if [[ "$4" == assistant ]]; then
      if ! compose current exec -T ollama ollama pull qwen2.5:1.5b; then
        echo "The website is running. Retry the model download with ./deploy.sh model HOST." >&2
        exit 1
      fi
    fi
    ;;
  rollback)
    previous=$(readlink previous || true)
    if [[ -z "$current" || -z "$previous" ]]; then echo "No previous release is available." >&2; exit 1; fi
    if ! activate "$previous"; then activate "$current"; exit 1; fi
    ln -sfn "$current" previous
    ln -sfn "$previous" current
    ;;
  status)
    compose current ps
    ;;
  logs)
    compose current logs --tail 100
    ;;
  model)
    compose current exec -T ollama ollama pull qwen2.5:1.5b
    ;;
  *)
    exit 2
    ;;
esac
