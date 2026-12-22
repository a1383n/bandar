# Container startup and logging

Make Docker Compose the default onboarding path. Build a compact non-root
image with CA certificates, gpgv, persistent cache storage and a readiness
probe. Make process log format and level configurable with safe defaults and
enable container log rotation. Verify the Compose startup path and both
log formats with the running service.

The amd64 image built successfully and the default Compose service answered
HTTP 200 on port 8088. The build used a build-only CA secret for this network.
Local process checks covered JSON, text and warn-level filtering. The image
includes the Alpine CA bundle and gpgv and starts as UID 65532.
