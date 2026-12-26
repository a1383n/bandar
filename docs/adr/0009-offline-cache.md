# 0009 Offline reuse and download history

**Status** Accepted for development

**Context** A short metadata TTL makes a warm package archive unusable when
the client cannot resolve its dependencies during a network outage.

**Decision** Supersede the digest-only default in [ADR 0004](0004-proxy-controls.md).
Keep revalidation deadlines separate from a bounded outage window. Permit
previous successful responses on selected failures or forced local operation
when origin directives and signed deadlines permit. Preserve digest checks.
Let protocol adapters identify downloadable artifacts. SQLite stores use
counts and last complete download times in the JSON entry. Batches of up to
128 credits flush before pruning, deletion, clean shutdown or another batch.
Only matching digests receive credits. Keep the existing exclusive GC lease.

**Alternatives** Unbounded reuse hides updates indefinitely. A durable write
on each download increased contention on the single SQLite connection.

**Consequences** Protecting popular files can exhaust capacity. Operators
must warm all dependencies, monitor space and rehearse offline installs.
Legacy entries lacking permission need a new full response. No schema change
is required. Old binaries must run with stale fallback disabled on rollback.

**Verification** Exercise disconnected npm resolution, restart, refusal cases,
concurrent downloads, retention boundaries and batch pruning. See the
[execution record](../development/plans/offline-cache.md).
