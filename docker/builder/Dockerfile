#
#       ███╗   ██╗██╗██╗  ██╗ █████╗ ██████╗ ███████╗
#       ████╗  ██║██║██║  ██║██╔══██╗██╔══██╗██╔════╝
#       ██╔██╗ ██║██║███████║███████║██████╔╝███████╗
#       ██║╚██╗██║██║██╔══██║██╔══██║██╔══██╗╚════██║
#       ██║ ╚████║██║██║  ██║██║  ██║██║  ██║███████║
#       ╚═╝  ╚═══╝╚═╝╚═╝  ╚═╝╚═╝  ╚═╝╚═╝  ╚═╝╚══════╝
#       DRAFTED BY [https://nih.ar] ON 24-12-2026
#       SOURCE [Dockerfile] LAST MODIFIED ON 29-12-2026
#

# bezel-builder — the toolchain for Bezel's release build (gtlbrunner, INTEGRATION.md).
# No source, no keys. When this file changes, bump the tag in .gitlab-ci.yml (bezel-builder:N+1).
FROM golang:1.27.5-alpine
RUN apk add --no-cache bash curl tar gzip coreutils
ENV CGO_ENABLED=0 GOTOOLCHAIN=local GOFLAGS=-trimpath
