#!/usr/bin/env bash
# Runs a command against a copy of the checkout inside a throwaway container on the runner's
# Docker daemon. Bind mounts cannot be used: the job container's paths do not exist on the dind
# host, so the workspace is copied in instead. The Docker socket is shared so Testcontainers
# can start PostgreSQL/Redis next to it.
set -euo pipefail
image="$1"; name="$2"; shift 2
[[ "$name" =~ ^[a-zA-Z0-9_.-]+$ ]]
trap 'docker rm -f "$name" >/dev/null 2>&1 || true' EXIT
docker create --name "$name" -w /workspace \
  -v /var/run/docker.sock:/var/run/docker.sock \
  -e TESTCONTAINERS_RYUK_DISABLED=true \
  --entrypoint "" "$image" "$@" >/dev/null
tar --exclude=./.git --exclude=./node_modules -cf - . | docker cp - "$name:/workspace"
docker start -a "$name"
