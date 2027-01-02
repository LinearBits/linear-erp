---
sidebar_position: 1
---

# Add-Ons Pipeline

`addons/` holds three standalone `@linearbits/sdk/addon` data packages with zero server runtime code:

| Add-On Package | Version | Consumed By | Embedded In Go |
| --- | --- | --- | --- |
| `@linearbits/industry-packs` | `1.1.0` | Templates → Industry packs, Operator console | `backend/internal/platform/industrypacks/packs.json` |
| `@linearbits/label-templates` | `1.1.1` | PriceTag Studio | Web-only (mounted via Vite source alias) |
| `@linearbits/locale-egypt` | `1.0.3` | Egyptian company provisioning | `backend/internal/platform/localepack/egypt.json` |

## Build & Verification Flow

- **Web**: The host mounts every add-on straight from `addons/*/src/` so edits reflect immediately in Vite without npm publishing.
- **Go Embeds**: Running `node scripts/generators/build-erp-packs.mjs` compiles `industry-packs` and `locale-egypt` into embedded JSON files (`packs.json` and `egypt.json`).
- **Hygiene Gate (`make web-arch`)**: Verifies every add-on retains `LICENSE`, `NOTICE`, `README.md`, and `package.json`, and `node scripts/generators/build-erp-packs.mjs --check` guards against drift.
