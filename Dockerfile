FROM --platform=$BUILDPLATFORM golang:1.26.8-bookworm@sha256:dc9ad6c05acc7a88e5b71bde60a5fe3bd4b9f0db209011711b464107438a8107 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
ARG TARGETOS
ARG TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -buildvcs=false -ldflags="-s -w" -o /bandar ./cmd/bandar

FROM debian:bookworm-slim@sha256:8fc23199a66929a35c183c2592c022cd5a99f07fd512fc0e1b9cee4b7329fe2c
RUN apt-get update \
 && apt-get install -y --no-install-recommends ca-certificates gpgv \
 && apt-get clean \
 && install -d -o 65532 -g 65532 -m 0700 /data
COPY --from=build /bandar /usr/local/bin/bandar
COPY configs/bandar.yaml /etc/bandar.yaml
ENV BANDAR_LISTEN=0.0.0.0:8080 BANDAR_DATA=/data
USER 65532:65532
VOLUME ["/data"]
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/bandar"]
CMD ["serve", "-config", "/etc/bandar.yaml"]
