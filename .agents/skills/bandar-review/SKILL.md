---
name: bandar-review
description: Review Bandar diffs, commits, pull requests, or architecture changes and report actionable findings.
---

# Bandar review

- Inspect the actual diff against the intended base, changed call sites,
  surrounding code, and tests. Read [repository rules](../../../AGENTS.md)
  and relevant [architecture constraints](../../../docs/architecture/overview.md).
- Trace correctness, trust and data integrity, concurrent lifetimes, resource
  cleanup, error paths, performance, compatibility, coverage, and operational
  behavior. Check rollback and old persisted data for lifecycle changes.
- Prioritize substantive findings. Classify them Critical (systemic integrity,
  security or data-loss risk), High (major behavior failure), Medium (material
  failure in narrower conditions), or Low (limited practical impact).
- For each finding include file and line, defect, impact, triggering conditions,
  and suggested correction. Label unconfirmed concerns and state missing
  evidence. Run focused verification when useful and report its limits.
  Leave code untouched in a review-only task.
