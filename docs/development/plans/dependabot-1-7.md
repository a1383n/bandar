# Dependabot batch 1–7

Integrate the seven reviewed heads on dev. Preserve the Go module baseline
and [storage boundaries](../../architecture/overview.md). Resolve shared
pins once, verify module sums, run project checks and smoke-test Docker.
Keep master untouched. Revert the affected merges if compatibility fails.

All seven heads are included. Removed the deprecated SQLite embed import
and stale YAML test checksums. Local go mod tidy -diff, go mod verify,
make check (including race), make e2e and Docker readiness passed.
Online govulncheck found no vulnerabilities in the source scan.
The updated QEMU and Buildx actions still need GitHub runner validation.
