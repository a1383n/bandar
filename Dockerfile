FROM --platform=$BUILDPLATFORM golang:1.26.12-alpine@sha256:4d2cf55d41880773be5cf6ad35fbdd53d3555d44e476a7892594482eac973bbe AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=secret,id=bandar_build_ca,target=/etc/ssl/certs/ca-certificates.crt ["go", "mod", "download"]
COPY cmd ./cmd
COPY internal ./internal
ARG TARGETOS
ARG TARGETARCH
ARG BANDAR_VERSION=0.1.0-dev
ENV CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH
ENV GOFLAGS="'-ldflags=-s -w -X main.version=${BANDAR_VERSION}'"
RUN --mount=type=secret,id=bandar_build_ca,target=/etc/ssl/certs/ca-certificates.crt ["go", "build", "-trimpath", "-buildvcs=false", "-o", "/bandar", "./cmd/bandar"]

FROM alpine:3.23@sha256:469c9ea410b9215eaee7976ba6c0639039b444be8e5d638f7abbada189971eb2
RUN --mount=type=secret,id=bandar_build_ca,target=/etc/ssl/certs/ca-certificates.crt ["apk", "--timeout", "30", "--repositories-file", "/dev/null", "--repository", "https://dl-cdn.alpinelinux.org/alpine/v3.23/main", "add", "--no-cache", "--upgrade", "gpgv", "busybox", "busybox-binsh", "ssl_client", "libcrypto3", "libssl3", "zlib"]
RUN ["install", "-d", "-o", "65532", "-g", "65532", "-m", "0700", "/data"]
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
