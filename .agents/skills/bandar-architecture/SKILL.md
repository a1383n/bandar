---
name: bandar-architecture
description: Design Bandar components, packages, interfaces, dependencies, major refactors, or new protocol adapters.
---

# Bandar architecture

- Read the [architecture overview](../../../docs/architecture/overview.md) and its governing ADR. Trace real imports, call sites, and the composition root. Sketch responsibility and dependency direction for the change.
- Compare the smallest workable design with alternatives. Account for data compatibility, migration, failure ownership, dependencies, and deployment overhead. Add abstractions only for concrete consumers. Treat requests to design future adapters as design work within the requested scope.
- Record significant decisions with the [ADR template](../../../docs/adr/TEMPLATE.md).

Review checklist

- [ ] Core stays protocol-agnostic and imports remain acyclic. Use `go list -deps ./...` and inspect direct imports.
- [ ] Adapter owns protocol semantics and preserves integrity through existing ports.
- [ ] Callers, persisted data, and single-binary operation have a compatibility story.
- [ ] Run affected tests and a build. Flag any contract that cannot express the proposed failure or lifecycle behavior before coding around it.
