#!/usr/bin/env bash
# Build the pinned engine client binaries into clients/ (next to DNSForge.exe).
#
#   scripts/build-engines.sh [GOOS] [GOARCH]     default: windows amd64
#
# Reads engines/lock.json (needs node, git and go). Every upstream is fetched at
# its pinned commit, built with -trimpath, and its license files are copied to
# clients/licenses/<engine>/. Output: clients/<engine>-client-<os>-<arch>[.exe]
# plus clients/SHA256SUMS-<os>-<arch>.txt.
set -euo pipefail

GOOS="${1:-windows}"
GOARCH="${2:-amd64}"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
OUT="$ROOT/clients"
TMP="$ROOT/.engines-src"
tag="$GOOS-$GOARCH"
ext=""
[ "$GOOS" = "windows" ] && ext=".exe"

export CGO_ENABLED=0
cd "$ROOT"
mkdir -p "$OUT" "$TMP"

for tool in node git go; do
  command -v "$tool" >/dev/null || { echo "missing required tool: $tool" >&2; exit 1; }
done

# lock <engine> <field>  -> value from engines/lock.json (relative path: works on Windows too)
lock() {
  node -e 'const l = require(require("path").resolve(process.argv[1])); const v = (l[process.argv[2]] || {})[process.argv[3]]; process.stdout.write(v === undefined ? "" : String(v));' \
    engines/lock.json "$1" "$2"
}

# fetch_source <engine> <repo> <commit> -> path of the checked-out upstream
fetch_source() {
  local key="$1" repo="$2" commit="$3" dir="$TMP/$1"
  if [ ! -d "$dir/.git" ]; then
    git init -q "$dir"
    git -C "$dir" remote add origin "$repo"
  fi
  git -C "$dir" fetch -q --depth 1 origin "$commit"
  git -C "$dir" checkout -q --force FETCH_HEAD
  echo "$dir"
}

copy_licenses() {
  local key="$1" src="$2" dst="$OUT/licenses/$1"
  mkdir -p "$dst"
  find "$src" -maxdepth 1 -type f -iname '*license*' -exec cp {} "$dst/" \;
}

build_engine() {
  local key="$1" repo commit pkg source path dir
  repo="$(lock "$key" repo)"
  commit="$(lock "$key" commit)"
  pkg="$(lock "$key" package)"
  source="$(lock "$key" source)"
  path="$(lock "$key" path)"

  if [ -z "$commit" ] || [ "$commit" = "PIN_BEFORE_RELEASE" ]; then
    echo "!! $key is not pinned in engines/lock.json" >&2
    exit 1
  fi

  echo "==> $key @ ${commit:0:9}  ($repo)"
  dir="$(fetch_source "$key" "$repo" "$commit")"
  copy_licenses "$key" "$dir"

  # soar: the upstream repo is only the license source; the client is our wrapper.
  if [ "$source" = "local" ]; then
    dir="$ROOT/$path"
  fi

  (cd "$dir" && go build -trimpath -ldflags "-s -w" -o "$OUT/$key-client-$tag$ext" "$pkg")
  echo "    built clients/$key-client-$tag$ext"
}

for key in masterdns stormdns cottendns soar; do
  build_engine "$key"
done

echo "==> checksums"
(
  cd "$OUT"
  sha256sum *-client-"$tag""$ext" > "SHA256SUMS-$tag.txt"
)
cat "$OUT/SHA256SUMS-$tag.txt"
echo "done: $OUT"
