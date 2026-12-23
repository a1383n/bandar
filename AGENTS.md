# Bandar engineering instructions

## Project

Bandar (بندر) is a self-hosted, read-only repository proxy and cache.
Operators configure named repositories for APT, Alpine apk, Docker/OCI,
npm and Composer 2. Clients use their existing package managers. One Go
process shares download limits, SQLite metadata and a local blob store.
Compose reads the operator’s local `bandar.yaml`. See [all five types](bandar.example.yaml).

Optimize for repeat installs and concurrent CI builds. Measure client
latency, origin traffic and resource cost together. Preserve freshness,
integrity, isolation and bounded failure under load. Hosting uploads,
arbitrary URL forwarding and private upstream credentials are out of scope.

The module is `github.com/a1383n/bandar`, with Go 1.26 as the baseline.
Check `go.mod` for the required patch version and `go version` for the active toolchain.

## Navigation

- [Command entry point](cmd/bandar/main.go) wires CLI, storage, transport, and shutdown.
- [Core](internal/core/) defines cache models, protocol policy, and storage ports.
- [Configuration](internal/config/), [gateway](internal/gateway/), [cache](internal/cache/),
  and [upstream client](internal/upstream/) implement the request path.
- [Protocol adapters](internal/protocols/) own path classification, freshness,
  upstream constraints and protocol-specific verification. The shared registry
  package handles archive links for npm and Composer.
- [Performance guide](docs/performance.md) defines repeatable workloads and metrics.
- [Storage](internal/storage/) contains filesystem blobs and the SQLite metadata index.
- [Local configuration](bandar.example.yaml), [Makefile](Makefile), and
  [integration tests](tests/integration/) cover typical development workflows.
- [Architecture](docs/architecture/overview.md) explains boundaries and the request lifecycle.
- [ADR 0001](docs/adr/0001-architecture.md) records the accepted architecture.
- [Status](docs/development/STATUS.md) records verified behavior and open questions.
- [Roadmap](docs/development/ROADMAP.md) covers milestones and release criteria.
- [Standards](docs/development/STANDARDS.md) covers durable implementation conventions.
- [Plans](docs/development/PLANS.md) defines how to persist complex work across sessions.

Use source and tests as implementation evidence. Check for applicable nested
`AGENTS.md` before editing a subtree, including when starting at the root.

## Engineering rules

- Put correctness, security, and integrity ahead of speed and cache hit rate.
- Prefer idiomatic Go, concrete implementations, and the standard library.
- Keep external dependencies minimal and justify their operational cost.
- Stream payloads and bound memory, disk use, request time, and concurrency.
- Preserve single-binary deployment and predictable failure and shutdown behavior.
- Keep a modular monolith. Avoid unnecessary frameworks, distributed components,
  and speculative implementations or abstractions for future protocols.

## Architecture and integrity

- Keep the core independent of concrete protocol, transport, and storage adapters.
- Preserve acyclic imports and wire concrete adapters at the command boundary.
- Introduce interfaces at real boundaries. Define them at the consumer when practical.
- Keep ecosystem rules in adapters. Test equivalent requests sharing a fill
  and distinct repositories or trust policies staying isolated. Keep registry
  link rendering per request and signed archive bytes unchanged.
- For hot path changes compare warm hits, cold fills and saturation with
  the same payload and concurrency. Report errors and refused work alongside
  latency and allocations. Avoid per-artifact metric labels.
- Publish complete artifacts only after required validation. Publish metadata references
  only after the referenced blob is safely available.
- Preserve signed upstream metadata byte-for-byte. Honor signature and checksum
  requirements and distinguish local content identifiers from trusted expectations.
- Never present expired signed metadata as fresh, including after an HTTP 304.

## Workflow

Before editing:

1. Check Git status and inspect the relevant code and tests.
2. Read the applicable architecture material and select the skills below.
3. Identify scope, compatibility constraints, and acceptance criteria.
4. Write a concise execution plan for nontrivial work using the plans guide.

During implementation:

1. Make focused changes and preserve existing caller behavior where practical.
2. Add tests for changed behavior and material failure paths.
3. Keep unrelated refactors out of the change.
4. Record significant architecture decisions using the [ADR template](docs/adr/TEMPLATE.md).

Before completion:

1. Format changed Go files and run relevant tests and `go vet` when applicable.
2. Run race detection for concurrency-sensitive changes.
3. Review the diff, including new files, for scope, integrity, and secret exposure.
4. Update persistent status after meaningful changes and report executed checks,
   blockers, and remaining limitations.

## Testing

- Place unit tests next to their implementation. Use package-local `testdata/`
  for fixtures where appropriate.
- Use `tests/integration/`, `tests/e2e/`, and `tests/benchmark/` when adding
  integration tests, end-to-end tests, and system benchmarks respectively.
- Keep default automated tests deterministic and independent of public internet.
- Report actual results. Preserve test strength when correcting failures.

## Git and safety

- Use `dev` as the default working branch unless the user directs otherwise.

- Preserve unrelated changes. Obtain permission for destructive Git operations.
- Commit, push, tag, or publish only with authorization. A push to `master`
  can automatically create a GitHub pre-release and publish an image after CI.
- Write Conventional Commit subjects as `type(scope): summary`, with an
  optional scope. Use `feat:` for features, `fix:` for fixes and security
  patches, and `perf:` for measured performance changes. These can publish a beta.
- Use `docs:`, `test:`, `ci:`, or `chore:` for changes confined to those
  areas. Choose the type by the actual change and review the squash commit
  subject when merging. Use a `BREAKING CHANGE:` footer with migration
  instructions for incompatible changes.
- Read [the release skill](.agents/skills/bandar-release/SKILL.md) before
  changing release automation, cutting a version, or recovering a publication.
- Keep credentials out of tracked files and redact secrets from reports and logs.
- Keep security settings enabled in tests. Treat external metadata and repository
  content as untrusted input.

## Skill routing

Select the primary skill under [.agents/skills](.agents/skills/) and add another
only when its specific workflow is needed. Load linked references on demand.

| Task | Skill |
| --- | --- |
| Implement cache behavior or fix routine Go code | `$bandar-development` |
| Diagnose an APT Hash Sum mismatch or change archive handling | `$bandar-apt` |
| Investigate high memory usage or other resource regressions | `$bandar-performance` |
| Review unsafe redirect behavior or another trust boundary | `$bandar-security` |
| Design a repository adapter or change an architectural boundary | `$bandar-architecture` |
| Fix a SQLite GC race or change storage lifecycle | `$bandar-storage` |
| Design verification, diagnose tests, or assess coverage | `$bandar-testing` |
| Change release automation, prepare a release, or recover publication | `$bandar-release` |
| Review a PR, commit, or proposed change | `$bandar-review` |
| Edit documentation only | Read the affected documents and check their claims and links. Use a skill if the underlying work calls for it. |

## Definition of done

Implementation, relevant tests, documentation, and verification evidence agree.
