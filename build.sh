#!/bin/sh
# Builds techo5-cat for the devices: static, no cgo.
#   bin/techo5-cat-arm    32-bit ARM (GOARM=7): every Echo Show build
#   bin/techo5-cat-arm64  64-bit ARM: the boards with a 64-bit kernel
#   bin/addon.json        the manifest TECHO5's add-on manager installs it by
# VERSION=1.2.3 ./build.sh stamps a version, which must be addon.json's: the catalog pins the release.
set -eu
cd "$(dirname "$0")"
python3 tools/draw.py assets >/dev/null
version=${VERSION:-$(git describe --tags --always --dirty 2>/dev/null || echo dev)}
manifest_version=$(sed -n 's/^[[:space:]]*"version":[[:space:]]*"\([^"]*\)".*/\1/p' addon.json)
if [ -n "${VERSION:-}" ] && [ "${VERSION#v}" != "$manifest_version" ]; then
	echo "build.sh: addon.json says version $manifest_version, not ${VERSION#v}" >&2
	exit 1
fi
ldflags="-s -w -X main.version=$version"
mkdir -p bin
export CGO_ENABLED=0 GOOS=linux
GOARCH=arm GOARM=7 go build -trimpath -ldflags "$ldflags" -o bin/techo5-cat-arm .
GOARCH=arm64 go build -trimpath -ldflags "$ldflags" -o bin/techo5-cat-arm64 .
cp addon.json bin/addon.json
(cd bin && sha256sum techo5-cat-arm techo5-cat-arm64 addon.json > SHA256SUMS)
ls -l bin/techo5-cat-arm bin/techo5-cat-arm64
