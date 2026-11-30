#!/bin/sh
# Checks the version before make release builds or signs anything.
# usage: release-guard.sh VERSION WAILS_JSON
#   VERSION     what `git describe --tags --always --dirty` printed
#   WAILS_JSON  cmd/patchwire-app/wails.json
set -u
version=${1:-}
wails=${2:-}
if ! printf '%s\n' "$version" | grep -Eq '^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$'; then
	echo "make release needs HEAD on a clean version tag, such as v1.2.3, with no changes since. git describe says \"$version\"."
	echo "Commit or stash your changes, then tag the commit with git tag vX.Y.Z."
	exit 1
fi
if [ ! -f "$wails" ]; then
	echo "Cannot read $wails."
	exit 1
fi
product=$(sed -n 's/.*"productVersion"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' "$wails" | head -n 1)
if [ "$product" != "${version#v}" ]; then
	echo "The tag is $version but productVersion in $wails is \"$product\"."
	echo "Set productVersion to \"${version#v}\", commit it, and move the tag to that commit. The app's Info.plist takes its version from there."
	exit 1
fi
