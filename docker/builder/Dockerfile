# bezel-builder — the toolchain for Bezel's release build (gtlbrunner, INTEGRATION.md).
# No source, no keys. When this file changes, bump the tag in .gitlab-ci.yml (bezel-builder:N+1).
FROM golang:1.24.7-alpine3.22
RUN apk add --no-cache bash curl tar gzip coreutils
ENV CGO_ENABLED=0 GOTOOLCHAIN=local GOFLAGS=-trimpath
