# Scripts

The web architecture check, the database test runner and the generators. Run them from the repository root with Node.js 24.19.0. All of them read files from the sibling `../linear-bits` checkout.

| Path | Command | Purpose |
| --- | --- | --- |
| `check-arch.mjs` | `make web-arch` | Checks shell layers, module isolation, host imports, import cycles, file sizes and add-on files |
| `fileSizeRatchet.mjs` | Read by `check-arch.mjs` | Production files over 600 lines and the size each may not exceed |
| `hostImportBaseline.json` | Read by `check-arch.mjs` | Older `@/` imports outside the allowed host paths |
| `integration-tests.mjs` | `make backend-test-database` | Runs the Go tests that need PostgreSQL, whole or in shards, and fails when one skips because it found no database |
| `integrationTests.lib.mjs` | Read by `integration-tests.mjs` | How packages are split into shards and which skips count. Tested by `integrationTests.test.mjs` |
| `generators/build-erp-packs.mjs` | `node scripts/generators/build-erp-packs.mjs` | Writes the industry pack and Egypt locale data that the Go build and seeds embed |
| `generators/build-erp-fields.mjs` | `node scripts/generators/build-erp-fields.mjs` | Splits list filter and sort metadata into one file per suite, and lists the business functions for the API reference |
| `generators/build-erp-menu.mjs` | `make menu` | Writes the sidebar and launcher data from the module manifests |

## Architecture check

```bash
node scripts/check-arch.mjs
```

A passing run prints the number of files checked, violations and cycles. The check needs no installed packages. The shared engine is `runSuiteArchGate` in `../linear-bits/packages/arch-tools`; only the ERP's own rules live here.

Both lists only shrink. When you split a large file, lower or remove its entry in `fileSizeRatchet.mjs`. When you remove an old host import, drop it from the baseline:

```bash
node scripts/check-arch.mjs --prune-frozen-imports
```

## Generators

```bash
make generated
```

This runs all three generators in check mode and fails when an output is out of date. Add `--check` to run one alone.

| Generator | Reads | Writes | Also needs |
| --- | --- | --- | --- |
| `build-erp-packs.mjs` | `addons/industry-packs/src`, `addons/locale-egypt/src` | `backend/internal/platform/industrypacks/packs.json`, `backend/internal/platform/localepack/egypt.json` and the matching seed files | Nothing |
| `build-erp-fields.mjs` | `backend/docs/openapi-metadata.json` | `web/apps/erp/kit/fields/<suite>.generated.ts`, `web/modules/workspace/knowledge/lib/apiFunctions.generated.ts` | Prettier from the host's npm packages |
| `build-erp-menu.mjs` | `web/modules/*/*/module.ts` | `web/apps/erp/shell/menu/<suite>.generated.ts` | The host's npm packages, because it runs through the host's `vite-node` |

[Generated files](../docs/DEVELOPMENT.md#generated-files) says when to run each one.
