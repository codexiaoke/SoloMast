#!/usr/bin/env bash
set -euo pipefail

# Installs the headless SoloMast Linux client (solomast CLI + solomast-device daemon),
# auto-links the official SoloMast Agent Skill, and optionally configures panel & systemd.

PANEL_URL=""
ROLE="client_only"
HOSTING="restricted"
FINGERPRINT=""
TRUST_SELF_SIGNED="0"
SYSTEM_WIDE="0"
BIN_DIR=""

usage() {
  cat <<'EOF'
SoloMast Headless Linux Client Installer

Usage:
  ./install.sh [options]

Options:
  --panel <url>            Primary SoloMast panel URL (http:// or https://)
  --fingerprint <sha256>   Trusted SHA-256 fingerprint for self-signed HTTPS panel
  --trust-self-signed      Accept and pin presented self-signed TLS fingerprint (TOFU)
  --role <role>            client_only (default) | dev_channel | edge_node
  --hosting <mode>         restricted (default) | full (only for edge_node)
  --system                 Install to /usr/local/bin and system systemd (requires root)
  --bin-dir <dir>          Override binary installation directory
  -h, --help               Show this help message
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --panel) PANEL_URL="$2"; shift 2 ;;
    --fingerprint) FINGERPRINT="$2"; shift 2 ;;
    --trust-self-signed) TRUST_SELF_SIGNED="1"; shift ;;
    --role) ROLE="$2"; shift 2 ;;
    --hosting) HOSTING="$2"; shift 2 ;;
    --system) SYSTEM_WIDE="1"; shift ;;
    --bin-dir) BIN_DIR="$2"; shift 2 ;;
    -h|--help) usage; exit 0 ;;
    *) echo "Unknown option: $1" >&2; usage; exit 1 ;;
  esac
done

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

if [[ -z "$BIN_DIR" ]]; then
  if [[ "$SYSTEM_WIDE" == "1" || "$(id -u)" == "0" ]]; then
    BIN_DIR="/usr/local/bin"
  else
    BIN_DIR="${HOME}/.local/bin"
  fi
fi

if [[ ! -f "${SCRIPT_DIR}/solomast" || ! -f "${SCRIPT_DIR}/solomast-device" ]]; then
  echo "Error: solomast and solomast-device binaries must be next to install.sh." >&2
  exit 1
fi

mkdir -p "$BIN_DIR"
install -m 0755 "${SCRIPT_DIR}/solomast" "${BIN_DIR}/solomast"
install -m 0755 "${SCRIPT_DIR}/solomast-device" "${BIN_DIR}/solomast-device"

echo "Installed binaries into ${BIN_DIR}:"
"${BIN_DIR}/solomast" version
"${BIN_DIR}/solomast-device" --version

# Auto-link official SoloMast bootstrap skill into any installed coding agents on this Linux host.
"${BIN_DIR}/solomast" agent sync || true

if [[ -n "$PANEL_URL" ]]; then
  LOGIN_ARGS=(login --panel "$PANEL_URL")
  if [[ -n "$FINGERPRINT" ]]; then
    LOGIN_ARGS+=(--fingerprint "$FINGERPRINT")
  elif [[ "$TRUST_SELF_SIGNED" == "1" ]]; then
    LOGIN_ARGS+=(--trust-self-signed)
  fi
  "${BIN_DIR}/solomast" "${LOGIN_ARGS[@]}"
fi

if [[ "$ROLE" == "dev_channel" || "$ROLE" == "edge_node" ]]; then
  INSTALL_ARGS=(device install --role "$ROLE" --hosting "$HOSTING" --bin "${BIN_DIR}/solomast-device")
  if [[ "$SYSTEM_WIDE" == "1" ]]; then
    INSTALL_ARGS+=(--system)
  fi
  "${BIN_DIR}/solomast" "${INSTALL_ARGS[@]}"
fi

case ":${PATH}:" in
  *":${BIN_DIR}:"*) ;;
  *)
    echo ""
    echo "Note: ${BIN_DIR} is not currently in PATH. Add it to your shell profile:"
    echo "  export PATH=\"${BIN_DIR}:\$PATH\""
    ;;
esac

echo ""
echo "SoloMast headless Linux client is ready. Run 'solomast status' to verify."
if [[ "$ROLE" == "edge_node" ]]; then
  echo "Check 'solomast device status'. If not paired, run 'solomast device pair' with a panel invitation."
fi
