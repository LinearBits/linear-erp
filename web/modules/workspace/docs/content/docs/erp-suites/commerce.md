---
sidebar_position: 3
---

# Commerce & POS Suite

Point-of-sale checkout, device pairing, product catalog, B2B wholesale contracts, promotions, gift cards, loyalty points, sales orders, deliveries, returns, and RMA.

## Backend Modules (10)

| Module | Title | Entities | Functions | Summary |
| --- | --- | --- | --- | --- |
| [`b2b`](../linear-erp/backend/modules/b2b.md) | B2B Wholesale | 2 | 2 | Wholesale contracts and price tiers for business customers |
| [`catalog`](../linear-erp/backend/modules/catalog.md) | Product Catalog | 8 | 12 | Products, variants, categories, brands, attributes, units of measure and barcode management. |
| [`giftcards`](../linear-erp/backend/modules/giftcards.md) | Gift Cards | 2 | 0 | Sell, top up and redeem gift cards, with a ledger of every balance change |
| [`loyalty`](../linear-erp/backend/modules/loyalty.md) | Loyalty Rewards | 4 | 2 | Loyalty programs: customers earn points on purchases and redeem them at the till |
| [`pos`](../linear-erp/backend/modules/pos.md) | Point of Sale | 11 | 43 | Cashier sessions, registers, cash management, and terminal config. |
| [`pos_session`](../linear-erp/backend/modules/pos_session.md) | POS Device & Cashier Sessions | 0 | 0 | Device pairing, cashier PIN/badge login, session tokens and tenant security for POS terminals. |
| [`promotions`](../linear-erp/backend/modules/promotions.md) | Promotions Engine | 1 | 5 | Promotions that discount sales at the till |
| [`returns`](../linear-erp/backend/modules/returns.md) | Returns & Exchanges | 0 | 2 | Customer returns, exchanges and refunds against the original sale |
| [`rma`](../linear-erp/backend/modules/rma.md) | RMA Management | 2 | 10 | Return authorization requests and the items they cover |
| [`sales`](../linear-erp/backend/modules/sales.md) | Sales | 14 | 61 | Sales orders, promotions, price lists, coupons, receipt templates and POS sales policies. |

## Frontend Modules (9)

| Module | Title | Route | Pages | Backend Modules |
| --- | --- | --- | --- | --- |
| `b2b` | B2B | `/erp/b2b` | 1 | `b2b` |
| `catalog` | Catalog | `/erp/catalog` | 8 | `catalog` |
| `giftcards` | Gift cards | `/erp/giftcards` | 1 | `giftcards` |
| `loyalty` | Loyalty | `/erp/loyalty` | 1 | `loyalty` |
| `pos` | Point of sale | `/erp/pos` | 14 | `pos` |
| `price-tags` | PriceTag Studio | `/erp/price-tags` | 6 | — |
| `promotions` | Promotions | `/erp/promotions` | 2 | `promotions` |
| `returns` | Returns | `/erp/returns` | 3 | `returns`, `rma` |
| `sales` | Sales | `/erp/sales` | 13 | `reports` |
