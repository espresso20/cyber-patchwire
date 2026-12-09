#!/bin/sh
# Build redscript's scc and libscc_lib.so for Linux from the upstream tag, and
# zip them in the layout a release uses (engine/tools/...), with redscript's
# licence. redscript publishes no Linux build; PatchWire's Linux setup
# installs this zip (setup install-redscript --from <zip>, or from the
# redscript-v<version> release of this repo once published).
#
# Usage: tools/redscript-linux.sh <version> <dist dir>
# Needs git, a Rust toolchain (cargo) and libclang (clang-devel / libclang-dev).
set -eu
version=${1:?version, like 1.0.5}
dist=${2:?dist folder}
case "$(uname -s)-$(uname -m)" in
Linux-x86_64) arch=x86_64 ;;
Linux-aarch64) arch=aarch64 ;;
*) echo "Build this on Linux (x86_64 or aarch64)." >&2; exit 1 ;;
esac
command -v cargo >/dev/null || { echo "cargo not found: install Rust (rustup.rs or your distro's rust package)." >&2; exit 1; }

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
git clone --quiet --depth 1 --branch "v$version" https://github.com/jac3km4/redscript.git "$work/src"
(cd "$work/src" && cargo build --release --locked -p scc -p scc-lib)

mkdir -p "$work/pkg/engine/tools"
cp "$work/src/target/release/scc" "$work/src/target/release/libscc_lib.so" "$work/pkg/engine/tools/"
cp "$work/src/LICENSE" "$work/pkg/LICENSE-redscript" 2>/dev/null || true
chmod 755 "$work/pkg/engine/tools/scc"
chmod 644 "$work/pkg/engine/tools/libscc_lib.so"

mkdir -p "$dist"
out=$(cd "$dist" && pwd)/redscript-v$version-linux-$arch.zip
rm -f "$out"
# Fixed times and order, so the same build gives the same zip.
find "$work/pkg" -exec touch -d '2000-01-01T00:00:00Z' {} +
(cd "$work/pkg" && find . -type f | sort | sed 's|^\./||' | zip -q -X -D "$out" -@)
echo "Built $out"
sha256sum "$out"
