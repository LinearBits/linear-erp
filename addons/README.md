# Add-ons

Data packages for the ERP: starter packs, label designs and country settings. Each one is an npm package with an `@linearbits/sdk/addon` manifest and no server code.

| Package | Version | What it provides |
| --- | --- | --- |
| [`@linearbits/industry-packs`](industry-packs/README.md) | 1.1.0 | Thirteen starter packs, such as a shop, a restaurant, a pharmacy counter, a repair workshop and an office. Each turns on a set of apps and creates receipt templates, draft business rules and switched-off workflows. |
| [`@linearbits/label-templates`](label-templates/README.md) | 1.1.1 | 255 price tag, shelf label, sign and retail ad designs for PriceTag Studio, with the label schema they are written in. |
| [`@linearbits/locale-egypt`](locale-egypt/README.md) | 1.0.3 | A bilingual chart of accounts, posting accounts, VAT zone and payroll income-tax bands for Egypt, in EGP. |

## How the ERP uses them

```mermaid
flowchart LR
  src["addons/*/src"] -->|"path aliases"| web["LinearBits web build"]
  src -->|"build-erp-packs.mjs"| json["packs.json, egypt.json"]
  json -->|"go:embed"| api["ERP backend"]
```

- **Web app.** The host mounts all three from their TypeScript source, so you can test a change without publishing a package.
- **Backend.** `scripts/generators/build-erp-packs.mjs` writes the industry packs and the Egypt locale to JSON files that Go embeds. Label templates are used only by the web app.

## Change an add-on

1. Edit the data under `src/`. Published ids never change, because saved records refer to them.
2. For `industry-packs` or `locale-egypt`, update the embedded copies from the repository root:

   ```bash
   node scripts/generators/build-erp-packs.mjs
   ```

3. Run the package's own tests. Each package README lists the one-time install command.

   ```bash
   npm --prefix addons/label-templates test
   ```

4. Run `make web-arch`. It fails when an add-on is missing its `LICENSE`, `NOTICE`, `README.md` or `package.json`.

CI runs `node scripts/generators/build-erp-packs.mjs --check` to confirm the embedded copies match.

## Add an add-on

Copy the shape of an existing one: `src/index.ts` for the data, `src/addon.ts` for the manifest, `test/` for its rules, plus `LICENSE`, `NOTICE`, `README.md`, `package.json` and a `tsconfig.json` that extends `tsconfig.base.json`. To make the web app see it, add its alias to `../linear-bits/web/scripts/lib/siblingSuites.mjs`.

## Shared files

| File | Purpose |
| --- | --- |
| `tsconfig.base.json` | Compiler options every add-on extends |
| `pack-config.mjs` | Runs before an npm pack. Writes the standalone compiler configuration that ships in the archive |
| `preview-notices.mjs` | Copies the license and notice beside each package's static preview pages |
| `check-preview-notices.mjs` | A test helper the packages import to confirm every preview page links to its license and notice |

## Report wrong data

Use the [add-on data error form](https://github.com/LinearBits/linear-erp/issues/new?template=addon_data_error.yml). Include the entry's id, the value you expected and a public source when you have one.
