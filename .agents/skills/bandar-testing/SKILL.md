---
name: bandar-testing
description: Design tests, diagnose test failures, assess coverage, or verify Bandar behavior changes.
---

# Bandar testing

Use [repository conventions](../../../AGENTS.md) for placement. Use table-driven
unit tests for input combinations, temporary directories and databases for
persistence, and httptest for upstream HTTP. Use fixed clocks and deterministic
signed archive fixtures where applicable. Place system benchmarks under the
repository benchmark convention and keep public network access out of default tests.

| Risk | Verification |
| --- | --- |
| Documentation | Check links, claims, and diff |
| Go behavior | Focused tests, go test ./..., go vet ./... |
| Shared state | Controlled interleavings and go test -race ./... |
| Persistence | Fault injection, reopen and recovery checks |
| Protocol or input parsing | Corpus, focused fuzzing, local integration or end-to-end client test |
| Build or packaging | go build ./cmd/bandar with temporary output |

Use gofmt on changed Go files or go fmt ./... when repo-wide editing is intended.
In review use gofmt -l with scoped files. Run go test -cover ./... when coverage
informs a decision. Prefer existing project targets when available. Record exact
commands, failures, skipped checks, and environment-dependent blockers.
