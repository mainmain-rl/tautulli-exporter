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
5. Open a pull request against `main` with a [conventional commit](https://www.conventionalcommits.org/) title (`fix: …`, `feat: …`): it drives the next version and the changelog. Use [the PR template](.github/pull_request_template.md) (GitHub pre-fills it).

## Where things live

| Topic | File |
|-------|------|
| Code structure & AI agent guidance | `AGENTS.md` |
| Build & run instructions | `README.md` |
| Pull request template | `.github/pull_request_template.md` |
| Pre-commit hooks | `.pre-commit-config.yaml` |

## Dev releases (preview Docker images)

To build a dev/preview Docker image, push a branch whose name starts with `dev`
(`dev-*` or `dev/*`). The `build_and_push_dev` workflow then builds the image on
every push and publishes it to GHCR tagged with the branch name, e.g. a branch
`dev-my-fix` produces `ghcr.io/mainmain-rl/tautulli-exporter:dev-my-fix`.

Dev images are for testing only — they are **not** official releases. Official
releases follow the semver tag + GitHub Release process documented in
[`AGENTS.md`](AGENTS.md).

## Code of conduct

Please be respectful and constructive in issues, discussions, and pull requests.

## License

By contributing, you agree that your contributions will be licensed under the project's license.
