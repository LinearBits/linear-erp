---
sidebar_position: 5
---

# Document Templates & PDF Engine

The **Templates** module (`/erp/templates`, `web/modules/workspace/templates/`) lets companies customize printable customer and vendor documents while keeping fallback standard layouts reliable.

## Capabilities

- **Handlebars Designer (`templates/designer`)**: Edit HTML/Handlebars templates for invoices, sales orders, quotations, receipts, and purchase orders with live sample data preview (`POST /api/v1/templates/preview`) and syntax validation (`POST /api/v1/templates/validate`).
- **Shared Partials (`templates/catalog`)**: Reusable header, footer, and tax-table fragments (`TemplatePartial`) shared across templates.
- **Standard Layouts & Industry Packs (`templates/standard`, `templates/packs`)**: Inspect built-in layouts and preview/apply industry starter packs (`@linearbits/industry-packs`).
- **Letters & Embedded Fonts (`templates/letters`)**: Fill printable company letters with UTF-8 downloads. Server-side PDF generation embeds **Noto Sans** and **Noto Naskh Arabic** (`backend/assets/fonts/`) for consistent bilingual rendering.
