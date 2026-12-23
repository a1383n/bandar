# Engineering standards

## Go and package boundaries

Use short domain names for packages and explicit names for units, ownership,
and time semantics. Keep transport, protocol policy, and persistence dependencies
at the boundaries in the [architecture overview](../architecture/overview.md).
Start with standard-library facilities. For a dependency, document the concrete
capability gap, alternatives, transitive and license impact, and update cost.

Wrap errors at useful boundaries with operation context and preserve error
identity where callers depend on it. Use recognizable errors for absence,
invalid data, and upstream or storage failure. Redact credentials and sensitive URLs.

Pass request contexts through I/O and storage calls. Document who owns each
reader, writer, and goroutine and how cancellation or shutdown unblocks it.
Bound queues, timeouts, in-flight work, and buffers. Measure resource changes
against representative cache hits, misses, and artifact sizes.

## Operations

Define documented defaults and validate configuration before accepting traffic.
Make network trust, cache limits, and storage paths explicit. Apply TLS,
repository isolation, and validation rules at the relevant trust boundaries.
Use structured logs with operation and outcome. Bound metrics label cardinality
and keep raw paths, credentials, and arbitrary query strings out of telemetry.

## Repository performance

For a new adapter, document route selection, metadata lifetime, archive
identity, signature ownership and allowed download hosts. Include a cold
install, a warm repeat with an empty client cache and an upstream failure.
For changes to shared work, use the [workload guide](../performance.md)
and report the effect on unrelated repositories under concurrent load.

## Verification and change records

Follow the test placement and determinism rules in [AGENTS.md](../../AGENTS.md).
Test invariants at their owning layer and exercise cross-layer failures where
unit tests cannot establish correctness. Document operator-visible behavior,
compatibility changes, and significant decisions. Keep changes scoped, preserve
existing work, and follow repository Git authorization rules.
