#!/usr/bin/env bash
# Rebuilds internal/importer/codeware_types.txt from a Codeware release zip:
# every class, struct and enum its scripts declare.
set -euo pipefail
zip=${1:?usage: scripts/codeware-types.sh Codeware-x.y.z.zip}
ver=$(basename "$zip" .zip); ver=${ver#Codeware-}
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
unzip -q "$zip" 'red4ext/plugins/Codeware/Scripts/*' -d "$tmp"
out=$(dirname "$0")/../internal/importer/codeware_types.txt
{
  echo "# Types declared by Codeware's scripts (red4ext/plugins/Codeware/Scripts), one per line."
  echo "# A mod that uses one of them in a type position needs Codeware. From Codeware $ver;"
  echo "# regenerate with scripts/codeware-types.sh <Codeware-x.y.z.zip>."
  grep -rhoE '^\s*(public\s+)?(native\s+)?((abstract|final|importonly)\s+)*(class|struct|enum)\s+\w+' "$tmp" --include='*.reds' |
    awk '{print $NF}' | sort -u
} > "$out"
echo "wrote $(grep -vc '^#' "$out") types to $out"
