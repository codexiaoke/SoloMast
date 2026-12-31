#!/bin/sh
# Keep the existing Git Bash entry point, including preparation on non-Windows hosts.
set -eu
here=$(CDPATH='' cd "$(dirname "$0")" && pwd)
SOLOMAST_WINDOWS_TUN=1 exec "$here/build-client.sh" "$@"
