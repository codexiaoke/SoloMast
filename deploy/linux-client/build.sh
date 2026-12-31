#!/usr/bin/env bash
set -euo pipefail

# Cross-compiles the headless pure-Go SoloMast Linux client (linux/amd64 & linux/arm64)
# with zero GUI, CGO, or panel PostgreSQL dependencies.

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
OUT_DIR="${1:-${ROOT_DIR}/dist/linux-client}"
VERSION="${SOLOMAST_VERSION:-0.1.0-dev}"
ARCHES="${SOLOMAST_ARCHES:-amd64 arm64}"

mkdir -p "$OUT_DIR"
rm -f "${OUT_DIR}/SHA256SUMS"

for ARCH in $ARCHES; do
  STAGE_DIR="$(mktemp -d)"
  PKG_NAME="solomast-linux-client-${VERSION}-linux-${ARCH}"
  PKG_DIR="${STAGE_DIR}/${PKG_NAME}"
  mkdir -p "$PKG_DIR"

  echo "Building headless Linux client (${ARCH})..."
  (
    cd "$ROOT_DIR"
    CGO_ENABLED=0 GOOS=linux GOARCH="$ARCH" go build -tags clientonly -trimpath -ldflags="-s -w" \
      -o "${PKG_DIR}/solomast" ./cmd/solomast
    CGO_ENABLED=0 GOOS=linux GOARCH="$ARCH" go build -trimpath -ldflags="-s -w" \
      -o "${PKG_DIR}/solomast-device" ./cmd/device
  )

  install -m 0755 "${ROOT_DIR}/deploy/linux-client/install.sh" "${PKG_DIR}/install.sh"
  install -m 0755 "${ROOT_DIR}/deploy/linux-client/uninstall.sh" "${PKG_DIR}/uninstall.sh"

  ARCHIVE="${OUT_DIR}/${PKG_NAME}.tar.gz"
  COPYFILE_DISABLE=1 tar --format=ustar -C "$STAGE_DIR" -czf "$ARCHIVE" "$PKG_NAME"
  rm -rf "$STAGE_DIR"
  echo "Created ${ARCHIVE}"
done

(
  cd "$OUT_DIR"
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum ./*.tar.gz > SHA256SUMS
  else
    shasum -a 256 ./*.tar.gz > SHA256SUMS
  fi
)

ls -lh "$OUT_DIR"
cat "${OUT_DIR}/SHA256SUMS"
