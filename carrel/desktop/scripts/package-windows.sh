#!/usr/bin/env bash
# The Windows installer of the desktop app (D-7): the app and the server beside
# it, packed by NSIS into one setup with three answers — just for me, for
# everyone on this computer, portable (frame desktop-3).
#
#   bash carrel/desktop/scripts/package-windows.sh
#
# Needs Go with cgo (gcc in PATH), the server's neighbours as its go.mod
# replaces expect, and NSIS (makensis; on the build machine it is the one
# winget installs, C:\Program Files (x86)\NSIS). Without makensis the payload
# is still built, and the script says what is missing.
#
# The result: dev/dist/carrel-desktop-<version>-win64-setup.exe
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
desktop="$(dirname "$here")"
repo="$(cd "$desktop/../.." && pwd)"
version="$(tr -d '[:space:]' < "$desktop/VERSION")"
commit="$(git -C "$repo" rev-parse --short HEAD)"
dist="$repo/dev/dist"
payload="$dist/carrel-desktop-$version-win64"
setup="$dist/carrel-desktop-$version-win64-setup.exe"

mkdir -p "$payload"

# SKIP_BUILD=1 keeps the payload that is already there (while the script of
# the installer is being worked on).
if [ -z "${SKIP_BUILD:-}" ] || [ ! -f "$payload/carrel.exe" ] || [ ! -f "$payload/carrel-server.exe" ]; then
  # The server beside the app carries the app's number: in local mode the pair
  # is the same (D-8). It is built without cgo, as the image builds it.
  (
    cd "$repo/carrel/server"
    CGO_ENABLED=0 go build -trimpath \
      -ldflags "-s -w -X main.version=$version -X main.commit=$commit" \
      -o "$payload/carrel-server.exe" ./cmd/carrel
  )

  # The app: its own number, cgo for what Wails links.
  (
    cd "$desktop"
    PATH="/c/msys64/ucrt64/bin:$PATH" CGO_ENABLED=1 CC=gcc go build -trimpath \
      -ldflags "-s -w -X main.version=$version" \
      -o "$payload/carrel.exe" .
  )
fi

# What makes the copy portable (D-7); the installer puts it into the chosen
# folder only for the third answer.
cat > "$payload/portable.txt" <<'EOF'
This file makes Carrel portable: the app keeps its data in the data folder
beside it and writes nothing to your profile. Without it the copy is installed
and keeps its data in your profile.
EOF

bytes=$(( $(stat -c %s "$payload/carrel.exe") + $(stat -c %s "$payload/carrel-server.exe") ))
mb=$(( (bytes + 999999) / 1000000 ))
echo "payload: $payload ($mb MB)"

if ! command -v makensis >/dev/null 2>&1; then
  echo "makensis was not found: the installer was not built. Install NSIS and run this again." >&2
  exit 1
fi

makensis -V2 \
  -DVERSION="$version" -DCOMMIT="$commit" -DPAYLOAD="$(cygpath -w "$payload")" -DSIZE_MB="$mb" \
  -DOUTFILE="$(cygpath -w "$setup")" \
  "$desktop/build/windows/installer/project.nsi"
echo "installer: $setup"