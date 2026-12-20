# AGENTS.md — `llm-gateway`

## Resume Protocol
When opening this repository in a new session:
1. Read `STATE.md` and `PLAN.md` immediately to resume from the exact checkpoint.
2. Check `git status` and `git branch -a`.

## Rules
- **Branching**: Never commit directly to `main`. Implement phases on a feature branch, run `go test -race ./...`, then merge into `main`.
- **Self-Contained Isolation**: Keep everything strictly inside this directory; zero shared files with sibling folders.
- **Size Cap**: Keep total directory size strictly under **1 GB** (`du -sh .`).

## Installed Local Skills (`.agents/skills/`)
- `golang-concurrency`
- `golang-testing`
- `golang-benchmark`
- `golang-error-handling`
- `golang-performance`
- `cache-stampede`
- `retry-amplification`
- `tail-latency`
- `e2e-testing-patterns`
- `technical-writing`
