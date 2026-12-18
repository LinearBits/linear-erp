# Linear ERP Add-ons (`linear-erp/addons/`)

Data add-on packages conforming to the `@linearbits/sdk/addon` manifest contract, mounted into the host web build from `src/` and embedded into the Go backend seed via `scripts/generators/build-erp-packs.mjs`.

| Package | Directory | Purpose |
| --- | --- | --- |
| `@linearbits/industry-packs` | [`industry-packs/`](./industry-packs/README.md) | Curated industry starter packs (charts of accounts, seed catalog, module presets) |
| `@linearbits/label-templates` | [`label-templates/`](./label-templates/README.md) | Built-in shelf/price-tag templates consumed by the Price Tags studio |
| `@linearbits/locale-egypt` | [`locale-egypt/`](./locale-egypt/README.md) | Egypt localization, ETA e-invoicing, and regional tax/currency presets |

## Shared Tooling

- `pack-config.mjs` — shared add-on pack metadata and build settings.
- `preview-notices.mjs` & `check-preview-notices.mjs` — preview/compliance notice definitions and verification check.
- `tsconfig.base.json` — shared TypeScript configuration inherited by each add-on package.

## Verification

Run `make generated` from the `linear-erp` root to verify embedded pack artifacts stay in sync with add-on sources.
