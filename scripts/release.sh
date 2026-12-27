#!/bin/sh
# Builds everything that is published, into dist/. Usage:
#   scripts/release.sh VERSION OWNER/REPO
# It uploads nothing.
set -eu
cd "$(dirname "$0")/.."
version="${1:?usage: scripts/release.sh VERSION OWNER/REPO}"
repo="${2:?usage: scripts/release.sh VERSION OWNER/REPO}"
from="https://github.com/$repo/releases/latest/download"

(cd web && npm ci --no-audit --no-fund && npm run -s build)
rm -rf dist
mkdir dist
build() {
	CGO_ENABLED=0 GOOS=$1 GOARCH=$2 go build -trimpath \
		-ldflags "-s -w -X main.version=$version -X main.release=$from" -o "dist/$3" ./cmd/falcon
	echo "built $3"
}
build linux amd64 falcon-linux-amd64
build linux arm64 falcon-linux-arm64
build windows amd64 falcon-windows-amd64.exe
sed "s|@RELEASE@|$from|" scripts/install.sh > dist/install.sh
sed "s|@RELEASE@|$from|" scripts/install.ps1 > dist/install.ps1
(cd dist && sha256sum falcon-* | tr -d "*" > checksums.txt && cat checksums.txt)
