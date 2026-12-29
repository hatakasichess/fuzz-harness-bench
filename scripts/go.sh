#!/bin/sh
# Runs the go command in the official image, for computers without Go.
#   scripts/go.sh bench go test ./...    # the first argument is the folder
set -eu
root=$(cd "$(dirname "$0")/.." && (pwd -W 2>/dev/null || pwd))
folder=$1
shift
MSYS_NO_PATHCONV=1 exec docker run --rm --cpus 4 \
  -v "$root:/src" -v fhb-gocache:/cache -e GOCACHE=/cache/build -e GOMODCACHE=/cache/mod \
  -e CGO_ENABLED=0 -e GOOS -e GOARCH -w "/src/$folder" golang:1.27-alpine "$@"
