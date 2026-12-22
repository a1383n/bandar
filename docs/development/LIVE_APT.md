# Live APT compatibility

Run `make live-apt` on a Linux host with Go, apt-get, public HTTPS access to
both archives, and current distribution archive keyrings. The test uses amd64
indexes for Ubuntu noble and Debian trixie and their respective updates pockets.
It leaves host APT sources, package state, and signature and expiry checks intact.

The default keyring paths are
`/usr/share/keyrings/ubuntu-archive-keyring.gpg` and
`/usr/share/keyrings/debian-archive-keyring.gpg`. To use keyrings from trusted
distribution packages in another location, pass `BANDAR_UBUNTU_KEYRING` and
`BANDAR_DEBIAN_KEYRING` with absolute paths. On a supported Ubuntu host with
the Debian keyring package available, `apt-get download debian-archive-keyring`
followed by `dpkg-deb -x` provides the Debian keyring without installing it.

For each archive, the test launches an independent Bandar instance with empty
storage, updates APT against both suites, and downloads `hello`. It removes
the downloaded file before the second download and requires identical bytes,
a higher Bandar hit counter, and an unchanged upstream request counter.

The test waits for Bandar's one-second metadata TTL and then updates again.
It requires an upstream request and logs the SHA-256 of APT's authenticated
updates-pocket InRelease. If the bytes change, the new hash and a successful
subsequent package download are required. A quick run can finish with
unchanged metadata. To require an observed rollover, poll once a minute with
a longer deadline:

```sh
BANDAR_APT_ROLLOVER_WAIT=6h BANDAR_APT_LIVE=1 \
  go test -timeout=7h -count=1 -v -run '^TestLiveAPT$' ./tests/e2e
```

Choose a Go test timeout longer than the polling window plus the time for the
initial update. A timeout without changed metadata means that no live rollover
was observed during that window. The test does not change upstream archives.

The default Debian origin is `https://deb.debian.org/debian`. If a mirror
transfer stalls, rerun against another official HTTPS mirror with
`BANDAR_DEBIAN_ORIGIN=https://ftp.debian.org/debian`. Ubuntu has a corresponding
`BANDAR_UBUNTU_ORIGIN` override.

`make e2e` also runs a deterministic local rollover with two signed Release
generations. The second generation changes the Packages index and its signed
checksum. The test requires APT to accept the changed signed bytes, fetch the
new index, and download the package.
