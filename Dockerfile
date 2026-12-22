FROM --platform=$BUILDPLATFORM golang:1.26.12-alpine AS build
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY cmd ./cmd
COPY internal ./internal
ARG TARGETOS
ARG TARGETARCH
ARG BANDAR_VERSION=0.1.0-dev
ENV CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH
RUN --mount=type=cache,target=/root/.cache/go-build \
    go build -trimpath -buildvcs=false -ldflags="-s -w -X main.version=${BANDAR_VERSION}" \
    -o /bandar ./cmd/bandar

FROM alpine:3.25
RUN apk add --no-cache --upgrade gpgv busybox busybox-binsh ssl_client libcrypto3 libssl3 zlib \
    && install -d -o 65532 -g 65532 -m 0700 /data

COPY --from=build /bandar /usr/local/bin/bandar
COPY configs/bandar.yaml /etc/bandar.yaml

ENV BANDAR_LISTEN=0.0.0.0:8080 BANDAR_DATA=/data
USER 65532:65532
VOLUME ["/data"]
EXPOSE 8080

HEALTHCHECK --interval=10s --timeout=3s --start-period=5s \
  CMD ["wget", "-q", "-O", "/dev/null", "http://127.0.0.1:8080/readyz"]
ENTRYPOINT ["/usr/local/bin/bandar"]
CMD ["serve", "-config", "/etc/bandar.yaml"]
