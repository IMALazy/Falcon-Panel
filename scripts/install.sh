#!/bin/sh
# Installs or updates Falcon Panel as a service. Usage:
#   curl -fsSL URL/install.sh | sudo sh
#   curl -fsSL URL/install.sh | sudo sh -s -- --join CODE
# On Alpine, which has neither curl nor sudo, as root:
#   wget -qO- URL/install.sh | sh
# The release script fills in the address.
set -eu
FROM="${FALCON_FROM:-@RELEASE@}"

fail() { echo "falcon: $1" >&2; exit 1; }

# Everything is in a function, so a download that breaks off runs nothing.
main() {
	[ "$(uname -s)" = Linux ] || fail "this installer is for Linux; on Windows use install.ps1"
	[ "$(id -u)" = 0 ] || fail "run this as root, for example with sudo"
	case "$(uname -m)" in
	x86_64 | amd64) arch=amd64 ;;
	aarch64 | arm64) arch=arm64 ;;
	*) fail "there is no Falcon for this processor ($(uname -m))" ;;
	esac
	name="falcon-linux-$arch"
	dir=$(mktemp -d)
	trap 'rm -rf "$dir"' EXIT
	if command -v curl >/dev/null 2>&1; then
		get() { curl -fSL --retry 3 -o "$2" "$1"; }
	elif command -v wget >/dev/null 2>&1; then
		get() { wget -O "$2" "$1"; }
	else
		fail "curl or wget is needed"
	fi
	get "$FROM/$name" "$dir/falcon"
	get "$FROM/checksums.txt" "$dir/checksums.txt"
	want=$(awk -v n="$name" '{ sub(/^[*]/, "", $2) } $2 == n { print $1 }' "$dir/checksums.txt")
	have=$(sha256sum "$dir/falcon" | awk '{ print $1 }')
	[ -n "$want" ] && [ "$want" = "$have" ] || fail "the download is damaged; try again"
	chmod 755 "$dir/falcon"
	"$dir/falcon" install "$@"
}
main "$@"
