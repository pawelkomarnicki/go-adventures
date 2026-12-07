#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")"
usage() {
  cat <<'HELP'
Usage
  ./deploy.sh setup HOST DOMAIN [--ollama]
  ./deploy.sh deploy HOST DOMAIN [--ollama]
  ./deploy.sh rollback HOST
  ./deploy.sh status HOST
  ./deploy.sh logs HOST
  ./deploy.sh model HOST

HOST is your server's IP address or SSH hostname. The script connects as root.
DOMAIN is a public DNS name pointed at the server, such as play.example.com.
HELP
}
if [[ ${1:-} == --help || ${1:-} == -h ]]; then usage; exit 0; fi
operation=${1:-}
host=${2:-}
if [[ ! "$host" =~ ^[a-zA-Z0-9][a-zA-Z0-9.:-]*$ ]]; then usage >&2; exit 2; fi
remote="root@$host"
case "$operation" in
  setup|deploy)
    domain=${3:-}
    profile=
    if [[ ! "$domain" =~ ^[a-zA-Z0-9][a-zA-Z0-9-]*(\.[a-zA-Z0-9][a-zA-Z0-9-]*)*\.[a-zA-Z][a-zA-Z0-9-]*$ ]]; then
      usage >&2; exit 2
    fi
    if [[ ${4:-} == --ollama ]]; then
      profile=assistant
    elif [[ $# != 3 ]]; then
      usage >&2; exit 2
    fi
    if [[ $# -gt 4 ]]; then usage >&2; exit 2; fi

    case "$(ssh "$remote" uname -m)" in
      x86_64) arch=amd64 ;;
      aarch64) arch=arm64 ;;
      *) echo "Use a Linux AMD64 or ARM64 server." >&2; exit 1 ;;
    esac
    bundle=$(mktemp -d)
    trap 'rm -rf "$bundle"' EXIT
    release="$(date -u +%Y%m%d%H%M%S)-${bundle##*.}"
    CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -trimpath -o "$bundle/go-adventures" ./app
    cp deploy/{Dockerfile,compose.yaml,Caddyfile,remote.sh} "$bundle/"
    remote_dir="/opt/go-adventures/releases/$release"
    ssh "$remote" "install -d -m 755 '$remote_dir'"
    ssh "$remote" "cat > '$remote_dir/remote.sh'" < deploy/remote.sh
    tar -C "$bundle" -cf - Dockerfile compose.yaml Caddyfile go-adventures |
      ssh "$remote" "bash '$remote_dir/remote.sh' release '$release' '$domain' '$profile'"
    printf 'Deployed https://%s\n' "$domain"
    ;;
  rollback|status|logs|model)
    if [[ $# != 2 ]]; then usage >&2; exit 2; fi
    ssh "$remote" "bash /opt/go-adventures/current/remote.sh '$operation'"
    ;;
  *) usage >&2; exit 2 ;;
esac
