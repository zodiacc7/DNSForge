#!/usr/bin/env bash
# Build the engine clients from the vendored sources in engines/src into
# engines/bundle/bin/. main.go embeds that directory, so the engines end up
# inside DNSForge.exe and no engine file has to sit next to the app.
#
#   scripts/build-engines.sh [GOOS] [GOARCH]     default: windows amd64
#
# Output: engines/bundle/bin/<engine>-client-<os>-<arch>[.exe],
#         engines/bundle/bin/licenses/<engine>/ and SHA256SUMS-<os>-<arch>.txt.
# The sources must match the commits in engines/lock.json (see engines/README.md).
set -euo pipefail

GOOS="${1:-windows}"
GOARCH="${2:-amd64}"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
OUT="$ROOT/engines/bundle/bin"
tag="$GOOS-$GOARCH"
ext=""
[ "$GOOS" = "windows" ] && ext=".exe"

export CGO_ENABLED=0
cd "$ROOT"

for tool in node go; do
  command -v "$tool" >/dev/null || { echo "missing required tool: $tool" >&2; exit 1; }
done

mkdir -p "$OUT"
# Drop the outputs of an earlier build; .gitkeep stays.
rm -rf "$OUT/licenses"
find "$OUT" -maxdepth 1 -type f \( -name '*-client-*' -o -name 'SHA256SUMS-*' \) -delete

# lock <engine> <field>  -> value from engines/lock.json
lock() {
  node -e 'const l = require(require("path").resolve(process.argv[1])); const v = (l[process.argv[2]] || {})[process.argv[3]]; process.stdout.write(v === undefined ? "" : String(v));' \
    engines/lock.json "$1" "$2"
}

# check_pin <engine> <dir>: the vendored copy must be the commit pinned in lock.json.
check_pin() {
  local key="$1" dir="$2" pin have
  pin="$(lock "$key" commit)"
  if [ -z "$pin" ] || [ "$pin" = "PIN_BEFORE_RELEASE" ]; then
    echo "!! $key is not pinned in engines/lock.json" >&2
    exit 1
  fi
  have="$(tr -d '[:space:]' < "$dir/.upstream-commit" 2>/dev/null || true)"
  if [ "$have" != "$pin" ]; then
    echo "!! $key: $dir is at ${have:-unknown}, lock.json pins $pin" >&2
    echo "   run scripts/vendor-engines.sh $key to refresh it" >&2
    exit 1
  fi
  if [ ! -f "$dir/.upstream-files.sha256" ]; then
    echo "!! $key: source manifest is missing; run scripts/vendor-engines.sh first" >&2
    exit 1
  fi
  (cd "$dir" && sha256sum --quiet -c .upstream-files.sha256) || {
    echo "!! $key: vendored source tree differs from its verified manifest" >&2
    exit 1
  }
  if [ "$key" = "soar" ]; then
    expected="$(lock soar version)"
    actual="$(cd "$dir" && go list -m -f '{{.Version}}' github.com/getlantern/soar)"
    if [ "$actual" != "$expected" ]; then
      echo "!! soar module version $actual does not match lock.json $expected" >&2
      exit 1
    fi
  fi
}

build_engine() {
  local key="$1" pkg source dir
  pkg="$(lock "$key" package)"
  source="$(lock "$key" source)"
  if [ "$source" = "local" ]; then
    dir="$ROOT/$(lock "$key" path)"
  else
    dir="$ROOT/engines/src/$key"
  fi
  check_pin "$key" "$dir"

  echo "==> $key @ $(tr -d '[:space:]' < "$dir/.upstream-commit" | cut -c1-9)"
  (cd "$dir" && go build -trimpath -ldflags "-s -w" -o "$OUT/$key-client-$tag$ext" "$pkg")

  # Preserve every upstream LICENSE/NOTICE file and its relative location.
  mkdir -p "$OUT/licenses/$key"
  while IFS= read -r -d '' file; do
    rel="${file#$dir/}"
    dest="$OUT/licenses/$key/$rel"
    mkdir -p "$(dirname "$dest")"
    cp "$file" "$dest"
  done < <(find "$dir" -type f \( -iname 'license*' -o -iname 'notice*' \) -print0)
  echo "    built engines/bundle/bin/$key-client-$tag$ext"
}

for key in masterdns stormdns cottendns soar; do
  build_engine "$key"
done

echo "==> checksums"
(
  cd "$OUT"
  sha256sum ./*-client-"$tag""$ext" > "SHA256SUMS-$tag.txt"
)
cat "$OUT/SHA256SUMS-$tag.txt"
echo "done: $OUT"
