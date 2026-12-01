#!/usr/bin/env bash

set -euo pipefail

repo_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")/../../.." && pwd)"
runtime_dir="$(mktemp -d "${TMPDIR:-/tmp}/komga-e2e.XXXXXXXX")"
postgres_image="${KOMGA_E2E_POSTGRES_IMAGE:-postgres:18-alpine}"
postgres_password="${runtime_dir##*.}"
backend_pid=""
font_directory=""

# ShellCheck 0.10 cannot follow the EXIT trap.
# shellcheck disable=SC2317
cleanup() {
  if [[ -n "$backend_pid" ]]; then
    kill -TERM "$backend_pid" 2>/dev/null || true
    wait "$backend_pid" || true
  fi
  if [[ -s "$runtime_dir/postgres.cid" ]]; then
    docker rm --force --volumes "$(<"$runtime_dir/postgres.cid")" >/dev/null || true
  fi
  rm -rf -- "$runtime_dir"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

if [[ -n "${KOMGA_E2E_BINARY:-}" ]]; then
  cp -- "$KOMGA_E2E_BINARY" "$runtime_dir/komga-next"
else
  (cd "$repo_dir" && go build -tags go_json -o "$runtime_dir/komga-next" ./cmd/komga)
fi
if [[ "${KOMGA_E2E_FONT_FIXTURE:-}" == 1 ]]; then
  font_directory="$runtime_dir/fonts"
  mkdir -p "$font_directory/Perf Sans"
  cp -- "$repo_dir/webui/react/node_modules/@fontsource-variable/plus-jakarta-sans/files/plus-jakarta-sans-latin-wght-normal.woff2" \
    "$font_directory/Perf Sans/regular.woff2"
fi
docker run --detach --rm --cidfile "$runtime_dir/postgres.cid" \
  --label com.komga-next.e2e=true \
  --publish 127.0.0.1::5432 --tmpfs /var/lib/postgresql \
  --env POSTGRES_DB=komga_e2e --env POSTGRES_USER=komga --env POSTGRES_PASSWORD="$postgres_password" \
  "$postgres_image" >/dev/null
postgres_id="$(<"$runtime_dir/postgres.cid")"
postgres_address="$(docker port "$postgres_id" 5432/tcp)"

postgres_ready=false
for ((attempt = 0; attempt < 60; attempt++)); do
  if docker exec "$postgres_id" pg_isready -h 127.0.0.1 -U komga -d komga_e2e >/dev/null; then
    postgres_ready=true
    break
  fi
  sleep 1
done
if [[ "$postgres_ready" != true ]]; then
  docker logs "$postgres_id" >&2
  exit 1
fi

if [[ -n "${KOMGA_E2E_RUNTIME_INFO:-}" ]]; then
  python3 - "$KOMGA_E2E_RUNTIME_INFO" "$postgres_id" "$runtime_dir" <<'PY'
import json, sys
from pathlib import Path
target = Path(sys.argv[1])
target.parent.mkdir(parents=True, exist_ok=True)
target.write_text(json.dumps({"container": sys.argv[2], "runtime": sys.argv[3]}) + "\n")
PY
fi

# Go loads .env from its cwd and gives it precedence over environment variables.
(
  cd "$runtime_dir"
  exec env -i PATH="$PATH" GIN_MODE=release LOG_LEVEL=warn \
    SERVER_HOST="${SERVER_HOST:?}" SERVER_PORT="${SERVER_PORT:?}" \
    DATABASE_HOST=127.0.0.1 DATABASE_PORT="${postgres_address##*:}" \
    DATABASE_NAME=komga_e2e DATABASE_USER=komga DATABASE_PASSWORD="$postgres_password" \
    JWT_SECRET="$postgres_password" TASK_POOL_POLLING_INTERVAL=200ms \
    STATIC_PATH="${KOMGA_E2E_STATIC_PATH:-}" FONTS_DATA_DIRECTORY="$font_directory" \
    "$runtime_dir/komga-next"
) >"$runtime_dir/komga.log" 2>&1 &
backend_pid=$!

status=0
wait "$backend_pid" || status=$?
backend_pid=""
if ((status != 0)); then
  cat "$runtime_dir/komga.log" >&2
fi
exit "$status"
