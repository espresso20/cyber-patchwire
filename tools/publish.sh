#!/bin/sh
# Checks that a release is ready, prints the gh command that publishes it, and
# runs it only after you answer y. Run it through make publish.
# usage: publish.sh DIST_DIR
set -u
dist=${1:-dist}
repo=espresso20/cyber-patchwire

if [ -n "$(git status --porcelain)" ]; then
	echo "The working tree has changes. Commit or stash them first, so the release matches a commit."
	exit 1
fi
tag=$(git describe --tags --exact-match HEAD 2>/dev/null || true)
if ! printf '%s\n' "$tag" | grep -Eq '^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$'; then
	echo "HEAD is not on a version tag such as v1.2.3. Tag the commit with git tag vX.Y.Z, then run make release."
	exit 1
fi
app="$dist/PatchWire-$tag-macos-arm64.zip"
cli="$dist/patchwire-cli-$tag-macos-arm64.zip"
for f in "$app" "$cli"; do
	if [ ! -f "$f" ]; then
		echo "Missing $f. Run make release on this tag first."
		exit 1
	fi
done
if [ ! -s RELEASE_NOTES.md ]; then
	echo "RELEASE_NOTES.md is missing or empty. Write the notes for $tag there. Git ignores that file."
	exit 1
fi

echo "This publishes $tag on GitHub:"
echo
echo "  gh release create $tag \"$app\" \"$cli\" --repo $repo --title \"PatchWire $tag\" --notes-file RELEASE_NOTES.md --verify-tag"
echo
echo "The tag must already be pushed. Anyone with PatchWire installed is offered the update once this runs."
printf 'Run it? [y/N] '
answer=
read -r answer || true
case "$answer" in
y | Y) ;;
*)
	echo "Nothing published."
	exit 1
	;;
esac
exec gh release create "$tag" "$app" "$cli" --repo "$repo" --title "PatchWire $tag" --notes-file RELEASE_NOTES.md --verify-tag
