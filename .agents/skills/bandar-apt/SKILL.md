---
name: bandar-apt
description: Implement or diagnose APT handling for Debian or Ubuntu metadata, indexes, by-hash, Hash Sum mismatches, or package artifacts.
---

# Bandar apt

- Read the [APT consistency reference](references/consistency.md) for the affected resource and [architecture overview](../../../docs/architecture/overview.md) for policy ownership.
- Trace the client request, cache key, HTTP representation and validators, active metadata generation, and expected digest provenance. For mismatches, compare observed bytes against the exact authenticated index or artifact record.
- Preserve signed bytes. Keep HTTP revalidation separate from signed freshness. Never extend Valid-Until after a 304. Document mutable-path limits and explicit offline outcomes.
- Verify with deterministic signed local archive fixtures when exercising authentication or generation behavior. Test affected resource types and rollover, mismatch, expiry, or outage as applicable. Preserve default client signature checks and distinguish client authentication from verification performed by Bandar.
