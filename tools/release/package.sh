#!/bin/sh
set -eu

# Build only. Publishing is restricted to the tag workflow.
tag=${1-}
case "$tag" in
  *[!v0-9.]*) tag='' ;;
esac
if [ "$#" -ne 1 ] || ! printf '%s\n' "$tag" | LC_ALL=C grep -Eq '^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$'; then
  echo 'Usage: ./dev package vMAJOR.MINOR.PATCH' >&2
  exit 2
fi

cd "$(dirname "$0")/../.."
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT
cp LICENSE "$stage/"
mkdir "$stage/assets"
for platform in darwin-arm64 linux-amd64; do
  CGO_ENABLED=0 GOOS=${platform%-*} GOARCH=${platform#*-} \
    go build -trimpath -buildvcs=false -ldflags "-s -w -X main.version=$tag" \
      -o "$stage/grid" ./cmd/grid
  archive="$stage/assets/grid-$tag-$platform.tar.gz"
  COPYFILE_DISABLE=1 tar -czf "$archive" -C "$stage" grid LICENSE
  tar -xOzf "$archive" grid | cmp - "$stage/grid"
  tar -xOzf "$archive" LICENSE | cmp - LICENSE
done
mkdir -p bin/release
mv "$stage/assets/"*.tar.gz bin/release/
