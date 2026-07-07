# syntax=docker/dockerfile:1

FROM --platform=$BUILDPLATFORM golang:1.22-alpine AS build
WORKDIR /src

ARG TARGETOS
ARG TARGETARCH

RUN apk add --no-cache ca-certificates tzdata

COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH:-amd64} go build -trimpath -ldflags='-s -w' -o /out/mos-exporter ./cmd/mos-exporter

FROM gcr.io/distroless/static-debian12:nonroot
LABEL org.opencontainers.image.source="https://github.com/Yayshan/mos-api-prometheus-exporter" \
      org.opencontainers.image.url="https://github.com/Yayshan/mos-api-prometheus-exporter" \
      org.opencontainers.image.title="mos-api-prometheus-exporter"
WORKDIR /app
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build /usr/share/zoneinfo /usr/share/zoneinfo
COPY --from=build /out/mos-exporter /mos-exporter
COPY LICENSE /licenses/LICENSE
COPY THIRD_PARTY_NOTICES.md /licenses/THIRD_PARTY_NOTICES.md
COPY licenses /licenses/upstream

EXPOSE 9108
ENV MOS_LISTEN_ADDR=:9108 \
    MOS_POLL_INTERVAL=15s \
    MOS_HTTP_TIMEOUT=5s \
    MOS_INSTANCE=mos \
    MOS_SITE=default
HEALTHCHECK --interval=30s --timeout=5s --start-period=20s --retries=3 CMD ["/mos-exporter", "healthcheck"]
USER nonroot:nonroot
ENTRYPOINT ["/mos-exporter"]
