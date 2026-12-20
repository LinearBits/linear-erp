# Scripts Index (`linear-erp/scripts/`)

| Path | Purpose |
| --- | --- |
| `check-arch.mjs` | Web layer DAG, module isolation, frozen host imports, cycle detection, and file-size ratchet (`make web-arch`) |
| `fileSizeRatchet.mjs` | Shrink-only ceiling table for ERP production web files (>600 LOC) |
| `hostImportBaseline.json` | Frozen legacy host `@/` import baseline (shrink-only via `--prune-frozen-imports`) |
| `generators/` | Generated ERP data builders (`build-erp-packs.mjs`, `build-erp-fields.mjs`, `build-erp-menu.mjs`, checked via `make generated`) |
