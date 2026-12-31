#!/usr/bin/env bash
set -euo pipefail

# Uninstalls the headless SoloMast Linux client binaries and systemd service.

SYSTEM_WIDE="0"
PURGE="0"
BIN_DIR=""

while [[ $# -gt 0 ]]; do
  case "$1" in
    --system) SYSTEM_WIDE="1"; shift ;;
    --purge) PURGE="1"; shift ;;
    --bin-dir) BIN_DIR="$2"; shift 2 ;;
    *) echo "Unknown option: $1" >&2; exit 1 ;;
  esac
done

if [[ -z "$BIN_DIR" ]]; then
  if [[ "$SYSTEM_WIDE" == "1" || "$(id -u)" == "0" ]]; then
    BIN_DIR="/usr/local/bin"
  else
    BIN_DIR="${HOME}/.local/bin"
  fi
fi

if [[ -x "${BIN_DIR}/solomast" ]]; then
  if [[ "$SYSTEM_WIDE" == "1" ]]; then
    "${BIN_DIR}/solomast" device uninstall --system || true
  else
    "${BIN_DIR}/solomast" device uninstall || true
  fi
fi

rm -f "${BIN_DIR}/solomast" "${BIN_DIR}/solomast-device"
echo "Removed solomast and solomast-device from ${BIN_DIR}."

if [[ "$PURGE" == "1" ]]; then
  rm -rf "${HOME}/.config/solomast" "${HOME}/.local/share/solomast/skill"
  echo "Purged SoloMast local configuration and canonical skill directory."
fi
