<div align="center">

# Label Templates

**The built-in price tags, shelf labels, promo signs, hang tags and retail ads of PriceTag Studio, with the label schema and element factories they are written in.**

[![License: AGPL-3.0-or-later](https://img.shields.io/badge/license-AGPL--3.0--or--later-2563eb)](LICENSE)
[![Version 1.1.1](https://img.shields.io/badge/version-1.1.1-0f766e)](package.json)
![255 templates](https://img.shields.io/badge/templates-255-0ea5e9)
![560 themes](https://img.shields.io/badge/themes-560-f59e0b)
![74 right-to-left designs](https://img.shields.io/badge/right--to--left-74-7c3aed)

[Why](#why-this-package) · [What's inside](#whats-inside) · [Use it](#use-it) · [Run it locally](#run-it-locally) · [Authoring](#authoring) · [Contributing](../../CONTRIBUTING.md)

</div>

## Why this package

A shop owner who opens PriceTag Studio wants a label that already works: the name where it reads, the price big enough to see from the aisle, the barcode where the scanner expects it, and Arabic set right to left. Each template here is a small function that lays a design out for the label's size, so it keeps its proportions on every stock and custom size it suits.

- **Any size.** A template builds its elements from the label's width and height, so it adapts to every stock and custom size instead of being a fixed drawing.
- **Real data.** Copy binds to the product with tokens such as `{name}` and `{pctOff}`, and price elements print the price, the was price or the unit price in the project's currency.
- **Arabic first-class.** 74 designs read right to left, with Arabic copy set in Cairo and prices in Eastern Arabic digits where the design asks for them.

## What's inside

| Set | Export | Templates | Themes | What it holds |
| --- | --- | --- | --- | --- |
| Retail ads | `AD_TEMPLATES` | 6 | 18 | Photo-led grocery and fashion flyers and posters. |
| Arabic campaigns | `ARABIC_TEMPLATES` | 60 | 120 | Right-to-left posters for weekly offers, Ramadan, Eid, openings and sales, with regional sample products. |
| Promo pack | `PROMO_TEMPLATES` | 11 | 27 | Discount posters and web banners drawn from reference artwork: slanted percents, broken prices, towers and leaderboards. |
| Compact stickers | `COMPACT_TEMPLATES` | 4 | 12 | Bilingual Arabic and English sale stickers and badges. |
| Clothes shop | `CLOTHES_TEMPLATES` | 101 | 202 | Fashion banners, lookbooks and sale signs. |
| Shelf and sale tags | in `TEMPLATES` | 18 | 55 | The everyday shelf label, rail strips and price cubes, was/now sale tags and signs, hang tags, seasonal tags and badges. |
| Printer labels | `LABEL_TEMPLATES` | 32 | 103 | Brother DK and thermal roll labels: shipping, address, barcode, product and badge labels. |
| Specialty labels | `SPECIALTY_TEMPLATES` | 23 | 23 | Trade-specific tags: bakery, pharmacy, electronics, jewellery, plant nursery and more. |

`TEMPLATES` is the gallery set (ads, Arabic, promo, compact, clothes and the shelf tags, 200 in all); `ALL_TEMPLATES` adds the printer and specialty labels. Every template has an id, a gallery category, a description, tags, one or more colour themes, the stock size it opens on, the size categories it suits, and, for most, a sample product and the locale and currency it was designed for.

## How it reaches PriceTag Studio

[Linear Pad](https://linearbits.com) installs this package at a pinned version. PriceTag Studio lists the templates in its gallery, draws them with its own renderer, and turns the one a shop owner picks into an editable design.

```mermaid
flowchart LR
  A["src/*Catalog.ts<br>templates, themes,<br>sample products"] -->|"npm package<br>@linearbits/label-templates"| B["Linear Pad build"]
  B --> C["PriceTag Studio<br>gallery, editor,<br>print and export"]
  A --> D["npm run pages:build<br>preview/ gallery"]
```

The package owns the label schema the templates are written in (`src/model.ts`): frames in millimetres, text, price, barcode, QR code, image, shape and line elements, and the product a label binds to. PriceTag Studio renders that schema, stores it in projects, and owns everything a shop owner saves: custom templates, preferences, projects and the stock size catalog. `STOCK_SIZES` records the size of each stock a template opens on, and Linear Pad's tests check it against that catalog.

## Use it

```js
import { ALL_TEMPLATES, defaultSize, getTemplate } from '@linearbits/label-templates';

const template = getTemplate('shelf-classic');
const size = defaultSize(template); // { widthMm: 60, heightMm: 30 }
const { background, elements } = template.build(size, template.themes[0]);
```

`getTemplate` takes a template id, or a saved `<template>:<theme>` id, and falls back to `shelf-classic`. `build` returns the label background, its elements in paint order, and any punch hole or fold line the design needs. The element factories the catalogs use (`rel`, `textFactory`, `priceFactory`, `shape`, `barcode`, `qrcode`, `defineThemes` and the rest) are exported too, with `DEFAULT_TEXT_STYLE` and `DEFAULT_PRICE_STYLE`. `barcode(id, frame, { symbology })` prints the product's `barcode` field as EAN-13 unless given another symbology the schema names, such as `EAN8` or `CODE128`.

## Run it locally

Use Node.js 24.19 or later and a sibling [LinearBits platform](https://github.com/LinearBits/linear-bits-oss) checkout with its SDK built. Run these commands from the parent of both checkouts. The test script builds the npm package and preview first.

```bash
git clone https://github.com/LinearBits/linear-erp-oss.git
cd linear-erp-oss
npm install --prefix addons --no-save --package-lock=false --legacy-peer-deps typescript@5.9.3 qrcode@1.5.4 ../linear-bits-oss/packages/sdk
npm --prefix addons/label-templates test
cd addons/label-templates
npm pack --dry-run
```

`npm run pages:build` writes a static gallery to `preview/`: open `preview/index.html` to browse every template, drawn as an SVG at its default size with sample product data, filter it by category or right-to-left designs, and open a template to see every theme. The gallery lays type out the way PriceTag Studio does (auto-fitted, right to left where the design asks) and draws each barcode in the symbology it names, but it is a review aid, not a pixel-exact copy of the app's renderer. A sample barcode value the app would refuse stops the build rather than being drawn as something else. It loads the label fonts from Google Fonts and falls back to system fonts offline.

## Repository layout

| Path | What it holds |
| --- | --- |
| `src/model.ts` | The label schema: frames, styles, elements, backgrounds and products, with the default text and price styles. |
| `src/types.ts` | The template contract: `LabelTemplate`, themes, sample defaults and the build result. |
| `src/elements.ts` | Element factories shared by the catalogs. |
| `src/catalog.ts` | The registry (`TEMPLATES`, `LABEL_TEMPLATES`, `ALL_TEMPLATES`, `getTemplate`, gallery categories) and the shelf and sale tags. |
| `src/*Catalog.ts` | Barrel re-exports for each set in the table above. |
| `src/arabic/` | Arabic poster helpers, curated themes, and split poster modules (`postersPart1..5.ts`). |
| `src/clothes/` | Clothing themes, shared layout builders, and split template modules (`templatesPart1..4.ts`). |
| `src/labels/` | Label helpers, curated themes, and split label template modules (`smallAndAddress.ts`, `roundAndBadges.ts`, `shippingAndThermal.ts`, `specialSaleArabic.ts`). |
| `src/promo/` | The promo pack: `kit.ts` re-exporting `artboard.ts`, `typography.ts`, `shapes.ts`, and `geometry.ts`, plus one file per promo template. |
| `src/stock.ts` | `STOCK_SIZES`, the size of each stock a template opens on, and `defaultSize`. |
| `scripts/render.mjs` | The gallery's SVG renderer, composed with helpers under `scripts/render/`. |
| `scripts/barcode.mjs` | PriceTag Studio's barcode encoder, ported for EAN-13, EAN-8, UPC-A and Code 128, so the gallery and the tests accept exactly the values the app does. |
| `scripts/build-pages.mjs` | Builds the gallery in `preview/`. |
| `test/` | The catalog rules and the gallery checks; `test/galleryStock.mjs` copies PriceTag Studio's stock sizes and the rule its gallery offers them by. |

## Authoring

Add a template to the catalog file of its set, or to `TAG_TEMPLATES` in `src/catalog.ts` for a shelf or sale tag. A template is an object with metadata and a `build(size, theme)` function that returns elements placed in millimetres, usually with `rel(size, x, y, w, h)` so the layout scales with the label. Size type with the catalog's `makePt` helper and turn on `autoFit` so copy shrinks to its box rather than spilling out.

- **Ids.** Give the template and each theme a new kebab-case id and never change a published one: saved designs record `<template>:<theme>`.
- **Size.** Pick `defaultSizeId` from `STOCK_SIZES`. To open on a stock that is not listed yet, add it there with its exact size from PriceTag Studio's size catalog; Linear Pad's tests fail when the two disagree. List the size categories the layout suits in `suitedSizes`, and set `minSizeMm` where the type would hit its floor, no larger than the default stock. A layout has to fit every stock the gallery offers it and custom sizes of any shape, so check the branch a tall design takes when it is laid on its side.
- **Themes.** Each theme sets `accent`, `accentInk`, `ink`, `muted` and `paper` colours; give every theme its own look.
- **Barcodes.** `barcode()` prints the product's `barcode` field as EAN-13. Give the sample product a value that symbology accepts, check digit included, and pass `{ symbology: 'CODE128' }` for a value too long for a GTIN, such as a parcel tracking number. Make the barcode wide enough for modules of at least 0.264 mm, the smallest GS1 allows at the till, on the default stock: about 30 mm for EAN-13 and 21.4 mm for EAN-8, quiet zones included.
- **Sample data.** Set `defaults` (locale, currency and a sample product with prices in minor units) when the design shows a specific product, and `seedProduct` when using the template should add that product to the project.
- **Arabic.** Set Arabic copy with `rtl: true` in Cairo, align it right or centre, and flag the template `rtl` when its layout reads right to left. A bilingual design that is not right to left carries the `arabic` tag or an Arabic locale.

Run `npm test` and open the gallery after every change.

## Quality checks

`npm test` builds the package and the gallery, then fails when any of these break:

- Every template id is unique, kebab-case and found by `getTemplate`, with or without a theme.
- Every template describes itself, opens on a known stock size, suits valid size categories, and has themes with their own ids and valid colours.
- Sample products use a currency and locale the schema knows, with whole minor-unit prices and a was price above the price.
- Every element every theme builds is one the label schema accepts: finite frames, known fonts and fields, valid colours, and path outlines PriceTag Studio keeps when it loads a design.
- Every element stays on the label at its default stock, on every stock PriceTag Studio's gallery offers the template, and on its default stock turned on its side and squared as custom sizes. No minimum size exceeds the default stock (the Bakery Card's is listed in `test/catalog.test.mjs` until its size is decided).
- Every barcode's sample value encodes in the symbology the barcode names, by the rules of PriceTag Studio's encoder, with modules at least 0.264 mm wide on the default stock, and every sample product barcode, printed or not, passes the check digit the app's preflight checks it against.
- Arabic copy is set right to left, `rtl` templates set right-to-left copy for an Arabic locale, and designs with Arabic copy are marked as Arabic.
- The set and template tests keep each layout's proportions: lock-ups stay together, copy stays inside its ribbons, shields, splashes and round dies, and every theme and layout stays distinct.
- The gallery draws every theme of every template, with unique ids and no unresolved values, and stops on a barcode value the app would refuse.

## Contributing

Read the [contribution guide](../../CONTRIBUTING.md) and use the [Add-on data error form](https://github.com/LinearBits/linear-erp-oss/issues/new?template=addon_data_error.yml) to report a printing problem. Include the template ID and label dimensions. Follow the [Code of Conduct](../../CODE_OF_CONDUCT.md) and [report security issues privately](../../SECURITY.md).

## License

The npm archive includes the TypeScript source and a standalone compiler configuration. To rebuild an extracted package with TypeScript 5.9.3 and the SDK installed, copy `dist/tsconfig.source.json` to `tsconfig.json` in the package root, then run `npm run build`. Keep `LICENSE.txt` and `NOTICE.txt` alongside the generated preview pages.

Copyright © 2026 Ahmed Abdelmaaboud / LinearBits. This add-on uses the [GNU Affero General Public License v3.0 or later](LICENSE). See [NOTICE](NOTICE) for attribution.
