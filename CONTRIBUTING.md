# Contributing

Thanks for contributing to tautulli-exporter! This is a community repo — issues, bug reports, and PRs are welcome.

## Before you start

- Open an issue or discussion for larger changes so we can align on the approach first.
- Keep PRs small and focused on one thing.

## How to contribute

1. Fork the repo and create a branch from `main`.
2. Make your changes.
3. Run the checks locally:

   ```bash
   pre-commit run --all-files
   go test ./...
   ```

4. If you add or change a metric, env var, or behavior, update `AGENTS.md` and `README.md` too.
5. Open a pull request against `main` using [the PR template](PR_TEMPLATE.md).

## Where things live

| Topic | File |
|-------|------|
| Code structure & AI agent guidance | `AGENTS.md` |
| Build & run instructions | `README.md` |
| Pull request template | `PR_TEMPLATE.md` |
| Pre-commit hooks | `.pre-commit-config.yaml` |

## Code of conduct

Please be respectful and constructive in issues, discussions, and pull requests.

## License

By contributing, you agree that your contributions will be licensed under the project's license.
