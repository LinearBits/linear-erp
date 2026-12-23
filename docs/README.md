# Documentation

Every document in this repository, grouped by what you want to do.

## Start here

| Document | Read it to |
| --- | --- |
| [README](../README.md) | See what Linear ERP does, start it and browse the modules |
| [Architecture](ARCHITECTURE.md) | Understand the runtime contract, suites, tenancy, web layers and checks |
| [Development](DEVELOPMENT.md) | Set up a workspace, run tests, add a module or link the ERP into a backend |
| [Configuration](CONFIGURATION.md) | Look up a setting or a startup error |
| [December 2026 upgrade](UPGRADE_2026_12.md) | Deploy this release to a server that already has workspaces |

## Work on a part of the suite

| Document | Covers |
| --- | --- |
| [Backend](../backend/README.md) | The Go module: layout, the 56 modules, commands and boundaries |
| [Audit log](archival.md) | How long entries are kept, why they cannot be changed, and the archive |
| [Web](../web/README.md) | The React code: layout, the 45 modules and the operator console |
| [ERP app](../web/apps/erp/README.md) | The shell, sessions, module manifests and the page kit |
| [Shared contracts](../packages/erp-shared/README.md) | Permission aliases and route paths that both sides must match |
| [Scripts](../scripts/README.md) | The web architecture check and the generators |
| [Agent instructions](../AGENTS.md) | Rules for automated contributors |

## Data add-ons

| Document | Covers |
| --- | --- |
| [Add-ons](../addons/README.md) | How add-ons reach the web app and the backend, and how to change one |
| [Industry packs](../addons/industry-packs/README.md) | Retail, café and wholesale starter packs |
| [Label templates](../addons/label-templates/README.md) | Price tags, shelf labels, signs and retail ads |
| [Egypt locale](../addons/locale-egypt/README.md) | Chart of accounts, VAT and payroll bands |

## Machine learning

| Document | Covers |
| --- | --- |
| [ML workspace](../ml/README.md) | Setup, images and lock files |
| [ERP ML service](../ml/services/erp/README.md) | The 34 tasks, commands, HTTP API and settings |
| [Task settings](../ml/services/erp/conf/README.md) | Training parameters, one file per task |
| [Labeling runtime](../ml/tooling/labeling/README.md) | Label Studio projects and suggested labels |

## Contribute and get help

| Document | Covers |
| --- | --- |
| [Contributing](../CONTRIBUTING.md) | Checks, the contributor agreement and review |
| [Support](../SUPPORT.md) | Where to ask and what to include |
| [Security](../SECURITY.md) | Private vulnerability reports |
| [Code of Conduct](../CODE_OF_CONDUCT.md) | Expected behavior |

## License and release

| Document | Covers |
| --- | --- |
| [License map](../LICENSE-MAP.md) | Which license covers which files |
| [Commercial license](../COMMERCIAL-LICENSE.md) | Production use beyond the public grant |
| [Contributor agreement](../CLA.md) | What you sign before a first merge |
| [Trademarks](../TRADEMARKS.md) and [attributions](../ATTRIBUTIONS.md) | Marks and third-party materials |
| [Release checklist](../RELEASE_CHECKLIST.md) | Steps before a source release |

## In the host repository

The [LinearBits platform](https://github.com/LinearBits/linear-bits) holds the guides for what it owns: [database and migrations](https://github.com/LinearBits/linear-bits/blob/main/docs/DATABASE.md), [deployment](https://github.com/LinearBits/linear-bits/blob/main/docs/DEPLOYMENT.md), [testing](https://github.com/LinearBits/linear-bits/blob/main/docs/TESTING.md) and [the module contract](https://github.com/LinearBits/linear-bits/blob/main/docs/MODULES.md).

## Images

| Folder | Contents |
| --- | --- |
| `docs/showcase/` | Images used by the README |
| `docs/screenshots/` | Product screenshots |
