# 0004 Proxy controls and isolation

**Status** Accepted for development

**Context** Several registries share one listener. Operators need targeted
refresh and invalidation without deleting shared content.

**Decision** Select an exact configured hostname before registry routing.
Keep a single unnamed registry for compatibility when it is the only one.
Authorize management separately on loopback. Invalidate one mapping under
the maintenance lease. Coalesce explicit refresh with equivalent fills.
Permit stale fallback only for digest-addressed data on transient failures.

**Alternatives** Public unauthenticated writes would enable cache disruption.
Deleting files would break shared references. Serving stale mutable metadata
would hide tag changes and signed archive expiry.

**Consequences** Use trusted Host forwarding and separate registry origins.
Management may return busy during active reads. No schema migration.

**Verification** Test host isolation, denied writes, concurrent refresh,
failure fallback and cache recovery.

**Related decisions** [Docker proxy](0003-docker-proxy.md)
