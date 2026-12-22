# APT test archive

This fixed fixture contains a synthetic `bandar-fixture` package and its
Packages index in plain and gzip forms. Release hashes were computed over the
exact index representations. InRelease and Release.gpg were produced from
Release at a fixed signing time using a disposable test-only key. The public
key is `archive.gpg`. The signing key was discarded. Trust this key only in
the isolated test APT configuration. The fixture omits Valid-Until to remain
usable across runs; expiry is exercised separately in integration tests.

The rollover fixture uses a separate disposable public key under `rollover/`.
Its two signed Release generations share the same package payload. The second
generation changes the Packages description and the signed index checksums.
The second plain and gzip indexes are checked in for deterministic replay.
