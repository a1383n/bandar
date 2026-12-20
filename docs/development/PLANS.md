# Execution plans

Use a plan for cross-component changes, migrations, protocol changes, or work
with consequential correctness or operational risks. Handle simple fixes
directly. Keep active cross-session plans in `docs/development/plans/`, creating
the directory when needed. Use a descriptive filename and link the active plan
from [status](STATUS.md) when it affects the project baseline.

## Plan format

- **Objective and scope** — Describe the outcome, boundaries, and non-goals.
- **Constraints** — Link relevant architecture, contracts, and ADRs.
- **Steps** — Order implementation, tests, and rollout or migration work.
- **Acceptance** — List observable outcomes and verification commands.
- **Risks and trade-offs** — Record failure modes, alternatives, and rollback.
- **Progress** — Mark completed and pending steps. Record evidence and the next step.
- **Discoveries** — Date findings that change assumptions or scope.
- **Final results** — Record executed checks, outcomes, and remaining limits.

Update the plan when important assumptions change. At completion keep the result
with the plan where it remains useful and remove stale active-plan pointers.
