#!/usr/bin/env bash
# Start a hardened sprout workspace container for a manual smoke test.
#
# Config is copied into the container; credential files are never copied. API
# keys can be injected via --api-key-env (not shown and not on argv) or
# entered in the running container. The source config files are read-only
# only for the copy.
#
# The container uses host networking and binds to 127.0.0.1, so the generated
# launcher can serve the standalone UI without the bearer-auth requirement
# used when a daemon is exposed at 0.0.0.0.
#
# Usage:
#   scripts/docker-workspace.sh [--image IMAGE] [--port PORT] [--dir PATH]
#                               [--no-mount] [--no-config] [--provider NAME]
#                               [--model MODEL] [--api-key-env NAME]
#
# When --provider is set, the container runs SPROUT_PROVIDER=NAME. The API key
# is passed read-only via --env-file: set the named shell variable before
# running the script, e.g. DEEPINFRA_API_KEY=... --api-key-env DEEPINFRA_API_KEY.
#
# Without --dir, prompts whether to mount a folder. Without a folder, uses
# temporary scratch space.

set -euo pipefail

DEFAULT_IMAGE="ghcr.io/sprout-foundry/sprout-workspace:v0.48.1"
DEFAULT_PORT=56000

usage() {
    cat <<'EOF'
Usage: scripts/docker-workspace.sh [options]

Options:
  --image IMAGE    Workspace image (default: ghcr.io/sprout-foundry/sprout-workspace:v0.48.1)
  --port PORT      Host port to bind at 127.0.0.1 (default: 56000)
  --dir PATH       Mount PATH at /workspace
  --no-mount       Do not prompt; use temporary scratch space
  --no-config      Do not copy host sprout config
  --provider NAME  Run this provider (SPROUT_PROVIDER)
  --model MODEL    Pass this model (SPROUT_MODEL)
  --api-key-env NAME
                  Name of a shell variable whose value is injected as the API key
                  for the selected provider (not printed, not passed on argv)
  -h, --help       Show this help
EOF
}

image="$DEFAULT_IMAGE"
host_port="$DEFAULT_PORT"
mount_override=""
skip_prompt=0
config_override=1
provider=""
model=""
api_key_env=""

while [[ $# -gt 0 ]]; do
    case "$1" in
        --image)
            [[ $# -ge 2 ]] || { echo "--image requires a value" >&2; exit 2; }
            image="$2"
            shift 2
            ;;
        --image=*)
            image="${1#--image=}"
            shift
            ;;
        --port)
            [[ $# -ge 2 ]] || { echo "--port requires a value" >&2; exit 2; }
            host_port="$2"
            shift 2
            ;;
        --port=*)
            host_port="${1#--port=}"
            shift
            ;;
        --dir)
            [[ $# -ge 2 ]] || { echo "--dir requires a value" >&2; exit 2; }
            mount_override="$2"
            shift 2
            ;;
        --dir=*)
            mount_override="${1#--dir=}"
            shift
            ;;
        --no-mount)
            skip_prompt=1
            shift
            ;;
        --provider)
            [[ $# -ge 2 ]] || { echo "--provider requires a value" >&2; exit 2; }
            provider="$2"
            shift 2
            ;;
        --provider=*)
            provider="${1#--provider=}"
            shift
            ;;
        --model)
            [[ $# -ge 2 ]] || { echo "--model requires a value" >&2; exit 2; }
            model="$2"
            shift 2
            ;;
        --model=*)
            model="${1#--model=}"
            shift
            ;;
        --api-key-env)
            [[ $# -ge 2 ]] || { echo "--api-key-env requires a value" >&2; exit 2; }
            api_key_env="$2"
            shift 2
            ;;
        --api-key-env=*)
            api_key_env="${1#--api-key-env=}"
            shift
            ;;
        --no-config)
            config_override=0
            shift
            ;;
        -h|--help)
            usage
            exit 0
            ;;
        --)
            shift
            break
            ;;
        *)
            echo "Unknown option: $1" >&2
            usage >&2
            exit 2
            ;;
    esac
done

[[ -n "$image" ]] || { echo "Image cannot be empty" >&2; exit 2; }
if [[ -n "$provider" && ("$provider" == -* || ! "$provider" =~ ^[A-Za-z0-9._/-]+$ ) ]]; then
    echo "Provider must contain only letters, digits, '.', '_', '-', and '/'" >&2
    exit 2
fi
if [[ -n "$model" && ("$model" == -* || ! "$model" =~ ^[A-Za-z0-9._/:-]+$ ) ]]; then
    echo "Model must contain only letters, digits, '.', '_', '-', '/', and ':'" >&2
    exit 2
fi
if [[ -n "$api_key_env" && ! "$api_key_env" =~ ^[A-Za-z_][A-Za-z0-9_]*$ ]]; then
    echo "--api-key-env must be an environment variable name" >&2
    exit 2
fi
if [[ -n "$api_key_env" && -z "$provider" ]]; then
    echo "--api-key-env requires --provider" >&2
    exit 2
fi
[[ "$host_port" =~ ^[0-9]+$ ]] && (( host_port >= 1 && host_port <= 65535 )) || {
    echo "Port must be a number from 1 to 65535" >&2
    exit 2
}

if ! python3 - "$host_port" <<'PY'
import socket
import sys

port = int(sys.argv[1])
sock = socket.socket()
try:
    sock.connect(("127.0.0.1", port))
except OSError:
    sys.exit(0)
finally:
    sock.close()
sys.exit(1)
PY
then
    echo "Port $host_port is already in use. Try another port, e.g. --port 56001" >&2
    exit 2
fi

home_volume=""
env_file=""
config_source=""

cleanup() {
    if [[ -n "$home_volume" ]]; then
        docker volume rm -f "$home_volume" >/dev/null 2>&1 || true
    fi
    if [[ -n "$env_file" && -f "$env_file" ]]; then
        rm -f -- "$env_file"
    fi
    if [[ -n "$config_source" && -d "$config_source" ]]; then
        rm -rf -- "$config_source"
    fi
}
trap cleanup EXIT INT TERM

env_file="/tmp/sprout-workspace-env.$$.$RANDOM"
: >"$env_file"
chmod 600 "$env_file"

if [[ -n "$provider" ]]; then
    printf 'SPROUT_PROVIDER=%s\n' "$provider" >>"$env_file"
fi
if [[ -n "$model" ]]; then
    printf 'SPROUT_MODEL=%s\n' "$model" >>"$env_file"
fi
if [[ -n "$api_key_env" ]]; then
        key_value="${!api_key_env:-}"
        if [[ -z "$key_value" ]]; then
            echo "Missing API key: shell variable $api_key_env is empty or unset" >&2
            exit 2
        fi
        if [[ "$key_value" == *$'\n'* || "$key_value" == *$'\r'* ]]; then
            echo "API key value must not contain newlines" >&2
            exit 2
        fi
        printf '%s=%s\n' "$api_key_env" "$key_value" >>"$env_file"
fi

mount_dir=""

if [[ -n "$mount_override" ]]; then
    mount_dir="$mount_override"
elif [[ "$skip_prompt" -eq 0 && -t 0 && -t 1 ]]; then
    read -r -p "Mount a folder at /workspace? [y/N] " answer
    if [[ "$answer" =~ ^([yY]|[yY][eE][sS])$ ]]; then
        read -r -p "Folder path: " mount_dir
    fi
fi

if [[ -z "$mount_dir" ]]; then
    # No host workspace is mounted. /workspace is a tmpfs in the container.
    mount_dir=""
fi

if [[ -n "$mount_dir" ]]; then
    if [[ ! -d "$mount_dir" ]]; then
        echo "Folder does not exist or is not a directory: $mount_dir" >&2
        exit 2
    fi
    mount_dir="$(cd "$mount_dir" && pwd)"
fi

if ! command -v docker >/dev/null 2>&1; then
    echo "docker is not on PATH" >&2
    exit 2
fi
if ! docker info >/dev/null 2>&1; then
    echo "docker is unavailable (start Docker Desktop, OrbStack, Colima, or Podman's docker shim)" >&2
    exit 2
fi

# Resolve sprout's config root — the same precedence the running daemon uses:
# SPROUT_CONFIG_DIR, legacy SPROUT_CONFIG, XDG_CONFIG_HOME, $HOME/.config.
config_root=""
if [[ -n "${SPROUT_CONFIG_DIR:-}" ]]; then
    config_root="$SPROUT_CONFIG_DIR"
elif [[ -n "${SPROUT_CONFIG:-}" ]]; then
    config_root="$SPROUT_CONFIG"
elif [[ -n "${XDG_CONFIG_HOME:-}" ]]; then
    config_root="${XDG_CONFIG_HOME%/}/sprout"
elif [[ -n "${HOME:-}" ]]; then
    config_root="${HOME%/}/.config/sprout"
fi

config_exists=0
if [[ -n "$config_root" && -d "$config_root" ]]; then
    cd "$config_root" && config_root="$(pwd -P)" && cd - >/dev/null
    config_exists=1
fi

use_config=0
if [[ "$config_override" -eq 1 ]]; then
    use_config="$config_exists"
    if [[ "$use_config" -eq 1 && -t 0 && -t 1 ]]; then
        read -r -p "Copy sprout config (credentials excluded)? [Y/n] " answer
        [[ "$answer" =~ ^([nN]|[nN][oO])$ ]] && use_config=0
    fi
fi

if [[ "$use_config" -eq 1 ]]; then
    # Strip state or session-specific data from the host config before the
    # container sees it.
    config_source="$(mktemp -d /tmp/sprout-workspace-config.XXXXXX)"
    SPROUT_DOCKER_PROVIDER="$provider" SPROUT_DOCKER_MODEL="$model" \
        python3 "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/sanitize-sprout-config.py" \
            "$config_root" "$config_source" || {
            echo "could not copy a clean config from $config_root; config copy was skipped" >&2
            rm -rf -- "$config_source"
            config_source=""
            use_config=0
        }
fi

if [[ "$use_config" -eq 1 && -n "$(find "$config_source" -type f -print -quit 2>/dev/null)" ]]; then
    home_volume="sprout-workspace-${RANDOM}-$$"
    if ! docker volume create "$home_volume" >/dev/null; then
        echo "Failed to create temporary home volume $home_volume" >&2
        exit 1
    fi

    echo "Copying sprout config…"
    if ! tar -C "$config_source" -czf - . | docker run --rm -i --user root \
        --read-only \
        --entrypoint /bin/sh \
        --volume "$home_volume:/home/sprout" \
        "$image" \
        -c 'set -eu; tar -xzf - -C /home/sprout; chmod 700 /home/sprout /home/sprout/.config /home/sprout/.config/sprout; chmod 600 /home/sprout/.config/sprout/*; chown -R 1000:1000 /home/sprout'; then
        docker volume rm -f "$home_volume" >/dev/null 2>&1 || true
        home_volume=""
        echo "Failed to copy the sprout config into the temporary home volume" >&2
        exit 1
    fi
elif [[ "$use_config" -eq 1 ]]; then
    rm -rf -- "$config_source"
    config_source=""
    echo "No supported sprout config files were found; config was not copied" >&2
fi
if ! docker image inspect "$image" >/dev/null 2>&1; then
    echo "Pulling $image…"
    docker pull "$image"
fi

container_name="sprout-workspace-${RANDOM}-$$"

cat <<EOF
Starting sprout workspace
  image:    $image
  workspace: ${mount_dir:-/workspace (tmpfs)}
  config:   $([[ -n "$home_volume" ]] && echo "copied to a temporary home volume (credentials excluded)" || echo "not copied")
  URL:      http://127.0.0.1:$host_port/
EOF

[[ -n "$provider" ]] && printf '  provider: %s\n' "$provider"
[[ -n "$model" ]] && printf '  model:    %s\n' "$model"
[[ -n "$api_key_env" ]] && printf '  api key:  injected via %s (not shown)\n' "$api_key_env"

if [[ -n "$api_key_env" ]]; then
    printf '\nThe API key from %s is injected via --env-file.\n' "$api_key_env"
else
    printf '\nEnter your sprout credentials in the container; credential files are not copied.\n'
fi

workspace_args=()
if [[ -n "$mount_dir" ]]; then
    workspace_args=(-v "$mount_dir:/workspace")
else
    workspace_args=(--tmpfs /workspace:size=512m,uid=1000,gid=1000,mode=1777)
fi

if [[ -n "$home_volume" ]]; then
    docker run --rm \
        --name "$container_name" \
        --read-only \
        --cap-drop ALL \
        --security-opt no-new-privileges \
        --cpus 2 \
        --memory 4g \
        --tmpfs /tmp:size=128m \
        --tmpfs /run:size=16m \
        -v "$home_volume:/home/sprout" \
        "${workspace_args[@]}" \
        --network host \
        --entrypoint /usr/bin/tini \
        --env-file "$env_file" \
        "$image" \
        -- /usr/local/bin/sprout agent --daemon --web-port "$host_port" --bind 127.0.0.1
else
    docker run --rm \
        --name "$container_name" \
        --read-only \
        --cap-drop ALL \
        --security-opt no-new-privileges \
        --cpus 2 \
        --memory 4g \
        --tmpfs /tmp:size=128m \
        --tmpfs /run:size=16m \
        --tmpfs /home/sprout:size=32m,uid=1000,gid=1000,mode=0700 \
        "${workspace_args[@]}" \
        --network host \
        --entrypoint /usr/bin/tini \
        --env-file "$env_file" \
        "$image" \
        -- /usr/local/bin/sprout agent --daemon --web-port "$host_port" --bind 127.0.0.1
fi
