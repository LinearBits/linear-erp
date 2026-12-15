# Contributing to LinearBits ERP

Start by reading [README](README.md) and setting up the sibling `../linear-bits-oss` checkout.

1. Reproduce the issue or describe the behavior you want to change.
2. Keep module boundaries strict (`make check` enforces Go DAG/layer rules, zero cross-module Go imports, frontend boundary rules, and ML architecture rules).
3. Verify your changes before opening a pull request:
   - `make check`
   - `GOWORK=off go -C backend test -short ./...`
   - From `../linear-bits-oss`: `npm --prefix web run test:erp` and `make erp-arch`
4. Use synthetic data for test fixtures (for example, RFC 2606 domains such as `example.test` and reserved/fictional phone numbers). Keep credentials, tokens, customer/employee records, and live tenant data out of issues, fixtures, and pull requests.

See [Security](SECURITY.md) for private reporting and the [Code of Conduct](CODE_OF_CONDUCT.md) for community expectations.

## Contributor agreement

Before your first pull request can merge, you sign the [LinearBits Contributor Assignment Agreement](CLA.md) by posting the comment the CLA bot asks for. It assigns the copyright in your contribution to LinearBits and grants you back a license to use your own work. LinearBits can then keep the project open source and also offer it under commercial terms. If you contribute for an employer, make sure you are allowed to sign for it.

Check the [license map](LICENSE-MAP.md) and preserve notices for third-party code and separately licensed material. Only contribute work you have the right to share.

Mark anything you did not write yourself with its source and license. Do not submit material you do not have the right to contribute.
