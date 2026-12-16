## What this change does

A clear and concise description of what the change does and why.

## Why it matters

- **User impact:** What does this change for users or operators?
- **Risk:** Low / medium / high, and why.

## Changes

List the files changed and what each does:

- `path/to/file.go` — what it changed

## Testing

How was this tested?

- `go test ./...`
- `pre-commit run --all-files`
- Manual steps (if any)

## Related files

- `AGENTS.md` — agent guidance, update if metrics, env vars, or behavior changed
- `README.md` — user-facing docs, update if user-visible behavior changed

## Checklist

- [ ] Tests pass (`go test ./...`)
- [ ] Pre-commit hooks pass (`pre-commit run --all-files`)
- [ ] Docs updated (`AGENTS.md`, `README.md`) if needed
- [ ] No breaking changes to public metrics or config

## Risk assessment

**Low / Medium / High** — brief justification.

---
For agent-guided changes, see [`AGENTS.md`](../AGENTS.md) for code structure and conventions.
