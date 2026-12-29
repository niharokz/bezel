#!/bin/sh

#
#       ███╗   ██╗██╗██╗  ██╗ █████╗ ██████╗ ███████╗
#       ████╗  ██║██║██║  ██║██╔══██╗██╔══██╗██╔════╝
#       ██╔██╗ ██║██║███████║███████║██████╔╝███████╗
#       ██║╚██╗██║██║██╔══██║██╔══██║██╔══██╗╚════██║
#       ██║ ╚████║██║██║  ██║██║  ██║██║  ██║███████║
#       ╚═╝  ╚═══╝╚═╝╚═╝  ╚═╝╚═╝  ╚═╝╚═╝  ╚═╝╚══════╝
#       DRAFTED BY [https://nih.ar] ON 24-12-2026
#       SOURCE [build-in-container.sh] LAST MODIFIED ON 29-12-2026
#

# build-in-container.sh — Bezel's release build inside bezel-builder (gtlbrunner); files → dist/release/
# Checks (gofmt, vet, tests), then one tar.gz per platform plus SHA256SUMS. Never uploads; works without CI.
set -eu
APP=bezel
VERSION=$(tr -d ' \n\r' < VERSION)
: "${BUILD_CACHE:=/build-cache}"
export GOCACHE="$BUILD_CACHE/go-build" GOMODCACHE="$BUILD_CACHE/go-mod" GOPATH="$BUILD_CACHE/go"
export CGO_ENABLED=0 GOTOOLCHAIN=local

# parallel work from the cgroup CPU quota, not nproc (INTEGRATION.md §4)
CPUS=$(awk '{ if ($1 == "max") print 0; else print int($1 / $2) }' /sys/fs/cgroup/cpu.max 2>/dev/null || true)
[ -n "$CPUS" ] && [ "$CPUS" -gt 0 ] || CPUS=$(( $(nproc) > 2 ? $(nproc) - 2 : 1 ))
export GOMAXPROCS=$CPUS

echo "▸ bezel $VERSION · $(go version | cut -d' ' -f3) · $CPUS CPUs"
unformatted=$(gofmt -l cmd internal plugins web)
[ -z "$unformatted" ] || { echo "✗ not gofmt-ed (run gofmt -w .):"; echo "$unformatted"; exit 1; }
go vet ./...
go test -count=1 ./...

rm -rf dist/release && mkdir -p dist/release
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT
for target in linux/amd64 linux/arm64 linux/arm/7; do
  os=${target%%/*}; rest=${target#*/}; arch=${rest%%/*}; arm=""
  [ "$arch" = arm ] && arm=${rest#*/}
  name=$APP-$VERSION-$os-$arch${arm:+v$arm}
  echo "▸ $name"
  mkdir -p "$stage/$name"
  GOOS=$os GOARCH=$arch GOARM=$arm go build -trimpath -ldflags="-s -w -X main.version=$VERSION" \
    -o "$stage/$name/$APP" ./cmd/bezel
  cp LICENSE README.md CHANGELOG.md config.example.yml docker-compose.example.yml "$stage/$name/"
  tar -C "$stage" -czf "dist/release/$name.tar.gz" "$name"
done
(cd dist/release && sha256sum -- * > SHA256SUMS)
ls -l dist/release
