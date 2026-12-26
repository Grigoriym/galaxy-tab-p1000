#!/bin/bash
# Builds out/dash (for the tablet) and out/dash-pc (dash-pc -png DIR), after the tests. Needs only Docker.
set -euo pipefail
cd "$(dirname "$0")"
CACHE=${XDG_CACHE_HOME:-$HOME/.cache}/galaxy-tab-dash
mkdir -p out "$CACHE"
docker run --rm -u "$(id -u):$(id -g)" -v "$PWD:/src" -w /src -v "$CACHE:/cache" \
	-e GOCACHE=/cache/build -e GOMODCACHE=/cache/mod -e GOFLAGS=-buildvcs=false -e CGO_ENABLED=0 golang:1.26-alpine sh -euc '
	go vet .
	go test .
	go build -trimpath -ldflags "-s -w" -o out/dash-pc . &
	GOARCH=arm GOARM=7 go build -trimpath -ldflags "-s -w" -o out/dash .
	wait $!'
ls -l out/dash out/dash-pc
