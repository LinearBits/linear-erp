---
sidebar_position: 3
---

# Label Templates

`@linearbits/label-templates` (`255 templates`, `560 themes`, `74 right-to-left designs`) supplies parametric, millimetre-accurate label and poster builders to **PriceTag Studio**.

## Template Collections

| Collection | Export | Templates | Themes | Coverage |
| --- | --- | --- | --- | --- |
| Retail ads | `AD_TEMPLATES` | 6 | 18 | Grocery & fashion photo flyers and posters |
| Arabic campaigns | `ARABIC_TEMPLATES` | 60 | 120 | RTL weekly offers, Ramadan, Eid, openings, and seasonal sales |
| Promo pack | `PROMO_TEMPLATES` | 11 | 27 | Discount posters, towers, leaderboards, and web banners |
| Compact stickers | `COMPACT_TEMPLATES` | 4 | 12 | Bilingual Arabic/English sale stickers |
| Clothes shop | `CLOTHES_TEMPLATES` | 101 | 202 | Apparel banners, lookbooks, and sale signs |
| Shelf & sale tags | `TEMPLATES` | 18 | 55 | Shelf labels, rail strips, cubes, was/now tags, hang tags |
| Printer labels | `LABEL_TEMPLATES` | 32 | 103 | Brother DK & thermal shipping, address, barcode, and badge rolls |
| Specialty labels | `SPECIALTY_TEMPLATES` | 23 | 23 | Bakery, pharmacy, electronics, jewellery, and nursery tags |

Every template's `build(size, theme)` function scales elements proportionally across supported `STOCK_SIZES` and validates EAN-13/EAN-8/Code 128 barcode module widths (`>= 0.264 mm`) and check digits.
