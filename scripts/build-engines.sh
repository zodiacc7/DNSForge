#!/usr/bin/env bash
# Build pinned engine client binaries for embedding (WhiteDNS-style).
# Usage: scripts/build-engines.sh [GOOS] [GOARCH]
# Outputs to clients/ + clients/SHA256SUMS.txt
set -euo pipefail
GOOS="${1:-windows}"
GOARCH="${2:-amd64}"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
OUT="$ROOT/clients"
TMP="$ROOT/.engines-src"
mkdir -p "$OUT"
cd "$ROOT"

tag="$GOOS-$GOARCH"
ext=""
[ "$GOOS" = "windows" ] && ext=".exe"

# Requires: git, go (>=1.24). Read engines/lock.json entries.
build_engine() {
  local key="$1" repo="$2" commit="$3" pkg="$4"
  local dir="$TMP/$key"
  echo "==> $key ($repo @ $commit)"
  if [ ! -d "$dir/.git" ]; then
    git clone --depth 50 "$repo" "$dir"
  fi
  git -C "$dir" fetch --depth 50 origin "$commit" || true
  git -C "$dir" checkout -q "$commit"
  (cd "$dir" && GOFLAGS=-trimpath GOOS="$GOOS" GOARCH="$GOARCH" \
    go build -o "$OUT/$key-client-$tag$ext" "$pkg")
  echo "    built clients/$key-client-$tag$ext"
}

# NOTE: commits in engines/lock.json must be pinned before a release.
# The entries below read the lock file with jq when available, else placeholders.
if command -v jq >/dev/null; then
  for key in masterdns stormdns cottendns; do
    repo=$(jq -r ".${key}.repo" engines/lock.json)
    commit=$(jq -r ".${key}.commit" engines/lock.json)
    pkg=$(jq -r ".${key}.build" engines/lock.json | sed -E 's/.* ([^ ]+)$/\\1/')
    if [ "$commit" = "PIN_BEFORE_RELEASE" ]; then
      commit=$(git ls-remote "$repo" HEAD | cut -f1)
      echo "!! $key not pinned — using HEAD ($commit); PIN IT in lock.json before release"
    fi
    build_engine "$key" "$repo" "$commit" "$pkg"
  done
else
  echo "jq not found — edit engines/lock.json commits and build manually." >&2
  exit 1
fi

echo "==> checksums"
( cd "$OUT" && sha256sum *"$tag$ext" > "SHA256SUMS-$tag.txt" )
echo "done. copy binaries into desktop/clients/ or embed with go:embed (see engines/README.md)"
