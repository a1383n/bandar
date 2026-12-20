---
name: bandar-security
description: Review Bandar trust boundaries or change upstream HTTP, redirects, authentication, configuration, file access, validation, cryptography, or dependencies.
---

# Bandar security

Map operator configuration, untrusted requests, upstream responses, disk, and
trust material against the [architecture overview](../../../docs/architecture/overview.md).
For each boundary identify the default policy, enforcement point, and failure outcome.

- [ ] Origin routing prevents SSRF and open proxy abuse. Enforce destination rules
  on redirects and actual connections, including DNS rebinding where applicable.
  Keep TLS verification active and scope credentials across redirects.
- [ ] Use maintained HTTP parsing and reject ambiguous framing at forwarding
  boundaries. Review request smuggling risks and bound headers, downloads,
  decompression, request duration, and parallel work.
- [ ] Check decoded and encoded path handling, traversal, symlinks, and storage-root
  permissions. Check representation keys and repository isolation for cache poisoning.
- [ ] Preserve signature and checksum verification. Use established crypto
  libraries, scoped trust material, and clearly identified digest provenance.
- [ ] Redact secrets and review dependency advisories, licenses, and transitive changes.

Verify defensive enforcement with deterministic tests for rejected inputs and
safe defaults. Flag any path that bypasses equivalent checks on a cache hit,
retry, redirect, or fallback.
