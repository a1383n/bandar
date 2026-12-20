---
name: bandar-development
description: Implement Bandar features, fix bugs, or make routine Go code changes.
---

# Bandar development

- Read [go.mod](../../../go.mod), check `go version`, and inspect the call sites, tests, and existing project commands. Prefer maintained Makefile targets if added. Follow [Bandar standards](../../../docs/development/STANDARDS.md).
- Reproduce the behavior with a focused test when practical. Keep code idiomatic, preserve context through blocking operations, wrap errors with operation context, and retain sentinel identity. Give each resource and goroutine a clear owner and termination path.
- Review dependency alternatives and justify every new module. Keep changes compatible with existing inputs and handle cancellation and partial failures.
- Run the reproducer, affected tests and applicable vet, plus race detection when ownership or concurrency changes. Update docs or status for durable behavior changes. Report toolchain or environment blockers with the command affected.
