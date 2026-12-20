# ADR 0001: Core Architecture

**Status:** Accepted

## Context

Bandar is a lightweight, high-performance, protocol-aware caching proxy for package repositories.

The architecture must support multiple repository ecosystems while maintaining minimal resource consumption and operational simplicity.

## Decision

Bandar will adopt a modular monolith architecture with the Ports and Adapters pattern.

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

New protocols and storage implementations can be introduced independently without rewriting the core engine.