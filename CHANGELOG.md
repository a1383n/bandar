# [0.1.0-beta.6](https://github.com/a1383n/bandar/compare/v0.1.0-beta.5...v0.1.0-beta.6) (2026-12-25)

### Features

* **cache:** queue burst traffic and configure per-repository download limits ([b225ccd](https://github.com/a1383n/bandar/commit/b225ccda3df657d19239ee65f95071c45544a75e))
* **logging:** enable HTTP access logs with request and repository details by default ([d6641bb](https://github.com/a1383n/bandar/commit/d6641bb012dc6ad98f8b43c7897301d09ce3bb3c))

# [0.1.0-beta.5](https://github.com/a1383n/bandar/compare/v0.1.0-beta.4...v0.1.0-beta.5) (2026-12-25)

### Features

* **gateway:** support repository routing by host and path ([4464c9d](https://github.com/a1383n/bandar/commit/4464c9d3711d03b9a3c2bac83809e802fd1683ed))

# [0.1.0-beta.4](https://github.com/a1383n/bandar/compare/v0.1.0-beta.3...v0.1.0-beta.4) (2026-12-23)

### Features

* **config:** unify repository configuration and document production deployment ([deec5cf](https://github.com/a1383n/bandar/commit/deec5cfdb518941472b1e56eef7aa7a07133ce75))

### BREAKING CHANGES

* **config:** Compose now mounts ./bandar.yaml and defaults to bandar:local. Copy the previous configuration to bandar.yaml or start from bandar.example.yaml. Retain the existing project name to reuse the data volume.

# [0.1.0-beta.3](https://github.com/a1383n/bandar/compare/v0.1.0-beta.2...v0.1.0-beta.3) (2026-12-22)

### Bug Fixes

* **compose:** allow published beta images in isolated pilot deployments ([59b26ea](https://github.com/a1383n/bandar/commit/59b26ea91c640111730a8d5a3f277209082afd33))

# [0.1.0-beta.2](https://github.com/a1383n/bandar/compare/v0.1.0-beta.1...v0.1.0-beta.2) (2026-12-22)

### Bug Fixes

* upgrade Alpine runtime packages and add ARM64 and proxy safety checks ([8d3a6a6](https://github.com/a1383n/bandar/commit/8d3a6a6a2d6b972f7fd8c0c767c09d5b3a276f68))
* validate signed APT index checksums regardless of section order ([83a337b](https://github.com/a1383n/bandar/commit/83a337bc4e5a4861c70712ce980a5ba9398846db))
* verify and repair cached blobs, reduce idle memory and harden proxy defaults ([4358d50](https://github.com/a1383n/bandar/commit/4358d50b8e6fa6b3800344a31726a2973e5bdcc1))

### Features

* add Alpine proxy caching and prepare the beta 2 pilot ([b46ad58](https://github.com/a1383n/bandar/commit/b46ad580294405d09cbc18fbeadd6709cac51bf5))
* add Docker pull-through proxies and cache management for APT and OCI ([6c94aaf](https://github.com/a1383n/bandar/commit/6c94aaf233e7fb7163b2b06ca4aa709ea4a1cffa))
* add public npm and Composer 2 proxy caching ([a16077a](https://github.com/a1383n/bandar/commit/a16077a7c63b7d3d5f338c4512e372a85d3d5d2a))
* expand Prometheus metrics and add Grafana dashboard and service status page ([8157abe](https://github.com/a1383n/bandar/commit/8157abe8dc0716a6f2572e4d94a19ce42e4dfefd))

# [0.1.0-beta.1](https://github.com/a1383n/bandar/compare/7527b5479241f87f8b813da80c73802984911496...v0.1.0-beta.1) (2026-12-22)

### Features

* **core:** define cache models and storage contracts ([9f07496](https://github.com/a1383n/bandar/commit/9f07496d26043d54811824b2343fb1e7309e06b6))
* harden Bandar deployment and verify APT compatibility ([ed28d19](https://github.com/a1383n/bandar/commit/ed28d195a4495d892bf02edd8d4826e6350bd12e))
* implement Bandar APT proxy development preview ([fb22e4b](https://github.com/a1383n/bandar/commit/fb22e4b681e60c376b5325a8f89928127ad38d57))
