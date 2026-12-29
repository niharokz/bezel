#
#       ███╗   ██╗██╗██╗  ██╗ █████╗ ██████╗ ███████╗
#       ████╗  ██║██║██║  ██║██╔══██╗██╔══██╗██╔════╝
#       ██╔██╗ ██║██║███████║███████║██████╔╝███████╗
#       ██║╚██╗██║██║██╔══██║██╔══██║██╔══██╗╚════██║
#       ██║ ╚████║██║██║  ██║██║  ██║██║  ██║███████║
#       ╚═╝  ╚═══╝╚═╝╚═╝  ╚═╝╚═╝  ╚═╝╚═╝  ╚═╝╚══════╝
#       DRAFTED BY [https://nih.ar] ON 24-12-2026
#       SOURCE [Dockerfile] LAST MODIFIED ON 27-12-2026
#

# Bezel — small, static, read-only.
FROM golang:1.27.5-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY . .
# the version is the one in VERSION, whatever a compose file says
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=$(tr -d ' \r\n' < VERSION)" -o /out/bezel ./cmd/bezel

FROM scratch
LABEL org.opencontainers.image.title="Bezel" \
      org.opencontainers.image.description="A rotary-dial homelab dashboard" \
      org.opencontainers.image.source="https://gitlab.com/niharokz/bezel" \
      org.opencontainers.image.licenses="MIT"
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /usr/local/go/lib/time/zoneinfo.zip /zoneinfo.zip
COPY --from=build /out/bezel /app/bezel
ENV ZONEINFO=/zoneinfo.zip \
    BEZEL_CONFIG=/config/config.yml
USER 65534:65534
EXPOSE 4781
HEALTHCHECK --interval=60s --timeout=5s --retries=3 CMD ["/app/bezel", "-healthcheck"]
ENTRYPOINT ["/app/bezel"]
