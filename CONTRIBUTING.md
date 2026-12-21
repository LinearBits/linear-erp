# Contributing to LinearBits ERP

Start with the [README](README.md), then follow [Development](docs/DEVELOPMENT.md) to set up the sibling checkouts. [Architecture](docs/ARCHITECTURE.md) explains the boundaries the checks enforce.

1. Reproduce the issue or describe the behavior you want to change.
2. Keep module boundaries strict (`make check` enforces Go DAG/layer rules, zero cross-module Go imports, frontend boundary rules, and ML architecture rules).
3. Verify your changes before opening a pull request:
   - `make check`
   - For web changes: `npm --prefix ../linear-bits/web run typecheck` and `npm --prefix ../linear-bits/web run test:erp`
   - For backend boundary changes: `make -C ../linear-bits erp-arch`, which runs the same architecture tests as the host builds them
   - For ML changes: `uv run ruff check .` and `uv run pytest services/erp`, from `ml/`
4. Commit regenerated files with the change that caused them. [Generated files](docs/DEVELOPMENT.md#generated-files) says which command to run.
5. Use synthetic data for test fixtures (for example, RFC 2606 domains such as `example.test` and reserved/fictional phone numbers). Keep credentials, tokens, customer/employee records, and live tenant data out of issues, fixtures, and pull requests.

See [Security](SECURITY.md) for private reporting and the [Code of Conduct](CODE_OF_CONDUCT.md) for community expectations.

## Contributor agreement

Before your first pull request can merge, you sign the [LinearBits Contributor Assignment Agreement](CLA.md) using the acceptance instructions in the agreement. It assigns the copyright in your contribution to LinearBits and grants you back a license to use your own work. LinearBits may license contributions under source-available, open-source or commercial terms. Check the [application scope](LICENSE-MAP.md#application-code) and identify third-party code and prior grants in your pull request. If you contribute for an employer, make sure you are allowed to sign for it.

If no bot responds, follow the **How to accept** section of [CLA.md](CLA.md) and link to your acceptance comment or arrange a paper signature as described there. Maintainers verify the agreement before merging a contribution.

Check the [license map](LICENSE-MAP.md) and preserve notices for third-party code and separately licensed material. Only contribute work you have the right to share.

Mark anything you did not write yourself with its source and license. Do not submit material you do not have the right to contribute.

## Review and merge

Open a focused pull request against `main`. Use a title that will make sense in the commit history. Link the issue, explain the trade-offs and include the checks you ran, their results and any gaps.

- A [code owner](.github/CODEOWNERS) reviews the change. A new change to the diff dismisses stale approvals.
- Resolve review conversations before merging. If an administrator is the only eligible reviewer and wrote the change, they can use the review exception on the pull request and record the reason there.
- Squash the pull request into one commit. GitHub removes the merged branch in this repository. Direct pushes, force pushes and deletion of the default branch are blocked.
- Treat `v*` and `release/*` tags as permanent. Publish a new version to correct a release.

See [Support](SUPPORT.md) for questions, the [code of conduct](CODE_OF_CONDUCT.md) for participation standards and the [security policy](SECURITY.md) for confidential reports.
