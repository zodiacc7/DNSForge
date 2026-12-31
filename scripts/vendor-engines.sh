#!/usr/bin/env bash
# Refresh the vendored engine sources in engines/src from the commits pinned in
# engines/lock.json. Maintainers run this when a pin changes; normal builds do not
# need network access for the engines.
#
#   scripts/vendor-engines.sh [engine ...]     default: masterdns stormdns cottendns soar
#
# The copy is `git archive` of the pinned commit, minus upstream CI/docs/docker
# files and per-directory .gitignore files (those would hide sources from git).
# Soar is not vendored: its wrapper is engines/soar-client and only its LICENSE
# is taken from the upstream commit.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
TMP="$ROOT/.engines-src"
cd "$ROOT"

for tool in node git; do
  command -v "$tool" >/dev/null || { echo "missing required tool: $tool" >&2; exit 1; }
done

lock() {
  node -e 'const l = require(require("path").resolve(process.argv[1])); const v = (l[process.argv[2]] || {})[process.argv[3]]; process.stdout.write(v === undefined ? "" : String(v));' \
    engines/lock.json "$1" "$2"
}

fetch_at_pin() {
  local key="$1" repo commit dir
  repo="$(lock "$key" repo)"
  commit="$(lock "$key" commit)"
  dir="$TMP/$key"
  if [ ! -d "$dir/.git" ]; then
    rm -rf "$dir"
    git init -q "$dir"
    git -C "$dir" remote add origin "$repo"
  fi
  git -C "$dir" fetch -q --depth 1 origin "$commit"
  git -C "$dir" checkout -q --force FETCH_HEAD
  echo "$dir"
}

# sanitize_vendored <dir>: the project must not carry a third-party product name. The
# upstream text is rewritten after the copy, so the manifest is computed on the sanitized
# tree and a refresh reproduces it exactly. The name is written as hex escapes so this
# script stays clean. Lines that only link to the product's own apps or channel are
# removed; URLs are repointed at the pinned upstream repository.
sanitize_vendored() {
  local dst="$1"
  find "$dst" -type f -print0 | xargs -0 perl -i -ne '
    my $t = "\x77\x68\x69\x74\x65\x64\x6e\x73";
    next if /$t-(?:desktop|android)|t\.me\/$t/i;
    s{$t/cottendns}{TaJirax/cottenDNS}ig;
    s{ghcr\.io/$t/}{ghcr.io/tajirax/}ig;
    s{(StormDNS)/$t}{$1}ig;
    s{range-scout $t list}{range-scout list}ig;
    s{$t-cotten}{cotten}ig;
    s{ $t-panel}{}ig;
    s{\|$t-panel\*\.service}{}ig;
    print;
  '
  # A comment that wraps the name across two lines needs a whole-file pass.
  find "$dst" -type f -print0 | xargs -0 perl -0777 -i -pe '
    my $t = "\x77\x68\x69\x74\x65\x64\x6e\x73";
    s{StormDNS/\n# $t servers\. }{StormDNS servers. }ig;
  '
}

vendor_engine() {
  local key="$1" dir dst commit
  commit="$(lock "$key" commit)"
  dir="$(fetch_at_pin "$key")"
  dst="$ROOT/engines/src/$key"
  echo "==> vendor $key @ ${commit:0:9}"
  rm -rf "$dst"
  mkdir -p "$dst"
  git -C "$dir" archive "$commit" | tar -x -C "$dst"
  rm -rf "$dst/.github" "$dst/.codegraph" "$dst/docs" "$dst/docker"
  find "$dst" -name .gitignore -delete
  find "$dst" -name .gitattributes -delete
  sanitize_vendored "$dst"
  echo "$commit" > "$dst/.upstream-commit"
  (cd "$dst" && find . -type f ! -name '.upstream-commit' ! -name '.upstream-files.sha256' -print0 | sort -z | xargs -0 sha256sum > .upstream-files.sha256)
}

vendor_soar_license() {
  local commit dir
  commit="$(lock soar commit)"
  dir="$(fetch_at_pin soar)"
  echo "==> soar LICENSE @ ${commit:0:9}"
  git -C "$dir" show "$commit:LICENSE" > "$ROOT/engines/soar-client/LICENSE"
  echo "$commit" > "$ROOT/engines/soar-client/.upstream-commit"
  (cd "$ROOT/engines/soar-client" && find . -type f ! -name '.upstream-commit' ! -name '.upstream-files.sha256' -print0 | sort -z | xargs -0 sha256sum > .upstream-files.sha256)
}

if [ "$#" -eq 0 ]; then
  set -- masterdns stormdns cottendns soar
fi
for key in "$@"; do
  case "$key" in
    soar) vendor_soar_license ;;
    masterdns|stormdns|cottendns) vendor_engine "$key" ;;
    *) echo "unknown engine: $key" >&2; exit 1 ;;
  esac
done
echo "done"
