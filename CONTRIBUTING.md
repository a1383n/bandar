# Contributing to Bandar

Read [AGENTS.md](AGENTS.md) for workflow and [engineering standards](docs/development/STANDARDS.md)
for conventions. Run `make check` before proposing Go changes. Use `make e2e`
when changing APT routes, trust, or cache behavior that affects clients. Report
the checks run and document compatibility, durability, and performance changes
when they matter to operators.
