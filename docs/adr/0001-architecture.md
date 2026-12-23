# ADR 0001: Core Architecture

**Status:** Accepted

## Context

Build hosts often download the same packages and layers. Operators need
one service they can run on a small Linux host. Repositories differ in
how they authenticate content, locate archives and expire metadata.
Sharing a file must never transfer trust between repositories.

## Decision

Use a modular monolith with ports and adapters. The command assembles
the gateway, protocol policies, cache engine, transport and local storage.
Adapters decide what a request means. The shared engine coordinates work
and publication. See the [request flow](../architecture/overview.md).

## Principles

- Protocol-agnostic core
- Protocol-aware adapters
- Explicit module boundaries
- Dependency inversion
- Content-addressable storage
- Streaming-first I/O
- Bounded resource consumption
- Atomic cache writes
- Minimal external dependencies
- Single binary deployment
- Security and consistency by default

## Constraints

- No mandatory external services
- No microservices
- No unnecessary frameworks
- No modification of signed repository metadata
- No unbounded memory buffers

## Consequences

One process can share download slots and deduplicate blobs across
repositories without a separate coordination service. Shared resources
also couple workloads. A burst of distinct downloads can delay or reject
other work. One process owns the data directory. Additional instances
need their own storage.

An adapter must define cache identity, mutable and immutable paths,
validation, destination restrictions and failure behavior before reuse
of the common engine is safe. Evaluate changes using [repeat installs
and concurrent workloads](../performance.md).
