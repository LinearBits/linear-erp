---
sidebar_position: 3
---

# PriceTag Studio

**PriceTag Studio** (`/erp/price-tags`, `web/modules/sales/price-tags/`) is a browser-based label and retail flyer designer backed by the `255` templates in `@linearbits/label-templates`.

## Key Features

- **Design Canvas & Elements**: Supports text, dynamic product tokens (`{name}`, `{pctOff}`), formatted currency prices (now/was/unit), EAN-13/EAN-8/UPC-A/Code 128 barcodes, QR codes, images, shapes, punch holes, and fold lines in millimetres.
- **Arabic & RTL Typography**: 74 built-in RTL templates using Cairo typography and optional Eastern Arabic numerals.
- **Stock Catalog & Print/Export**: Matches physical thermal roll, Brother DK, shelf strip, and flyer stock sizes, exporting print-ready sheets and vector assets.
- **Cloud Persistence & Conflict Merge**: Syncs projects locally and to PostgreSQL (`erp-price-tags`). When another device updates a closed or concurrent project, **Compare & merge** highlights conflicting fields, preserves independent label/product copies, and lets authors resolve safely.
