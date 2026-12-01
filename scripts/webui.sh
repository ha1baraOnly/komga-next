#!/usr/bin/env bash

set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
WEBUI_DIR="${WEBUI_DIR:-$ROOT_DIR/webui/react}"
if [[ "$WEBUI_DIR" != /* ]]; then
  WEBUI_DIR="$ROOT_DIR/$WEBUI_DIR"
fi

usage() {
  echo "Usage: scripts/webui.sh {deps|build|dev|test|lint|typecheck|e2e|e2e:install} [arguments...]" >&2
}

if [[ $# -eq 0 ]]; then
  usage
  exit 2
fi
COMMAND="$1"
shift
case "$COMMAND" in
  deps|build|dev|test|lint|typecheck|e2e|e2e:install) ;;
  *) usage; exit 2 ;;
esac

if [[ ! -f "$WEBUI_DIR/package.json" || ! -f "$WEBUI_DIR/.nvmrc" ]]; then
  echo "[webui] source not found: $WEBUI_DIR" >&2
  exit 1
fi
cd "$WEBUI_DIR"

REQUIRED_NODE="$(tr -d '[:space:]' < .nvmrc)"
ACTUAL_NODE="$(node --version)"
if [[ "$ACTUAL_NODE" != "v$REQUIRED_NODE" ]]; then
  echo "[webui] Node $REQUIRED_NODE required; found $ACTUAL_NODE. Select the runtime before running this command." >&2
  exit 1
fi
REQUIRED_NPM="$(node -p "require('./package.json').packageManager.replace(/^npm@/, '')")"
ACTUAL_NPM="$(npm --version)"
if [[ "$ACTUAL_NPM" != "$REQUIRED_NPM" ]]; then
  echo "[webui] npm $REQUIRED_NPM required; found $ACTUAL_NPM." >&2
  exit 1
fi

if [[ "$COMMAND" != deps && ! -x node_modules/.bin/vite ]]; then
  echo "[webui] Dependencies missing. Run scripts/webui.sh deps first." >&2
  exit 1
fi

case "$COMMAND" in
  deps) exec npm ci "$@" ;;
  build) exec npm run build -- "$@" ;;
  dev) exec npm run dev -- "$@" ;;
  test) exec npm run test -- "$@" ;;
  lint) exec npm run lint -- "$@" ;;
  typecheck) exec npm run typecheck -- "$@" ;;
  e2e|e2e:install) exec npm run "$COMMAND" -- "$@" ;;
esac
