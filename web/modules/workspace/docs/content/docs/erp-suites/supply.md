---
sidebar_position: 4
---

# Supply Chain & Inventory Suite

Multi-warehouse stock tracking, batch/serial traceability, stock assemblies, procurement, RFQs, supplier pricing, goods receiving, landed costs, and demand forecasting.

## Backend Modules (5)

| Module | Title | Entities | Functions | Summary |
| --- | --- | --- | --- | --- |
| [`forecasting`](../linear-erp/backend/modules/forecasting.md) | Demand Forecasting | 2 | 4 | Forecast models and the demand predictions they produce |
| [`inventory`](../linear-erp/backend/modules/inventory.md) | Inventory | 14 | 37 | Warehouses, stock levels, movements, goods receipts and transactional stock updates. |
| [`purchasing`](../linear-erp/backend/modules/purchasing.md) | Purchasing | 5 | 10 | Purchase orders, vendor quotations and procurement. |
| [`receiving`](../linear-erp/backend/modules/receiving.md) | Receiving & Putaway | 0 | 4 | Goods receipts against purchase orders and putaway into warehouse stock |
| [`vendors`](../linear-erp/backend/modules/vendors.md) | Vendor Management | 3 | 3 | Vendor records, their price lists and the contracts agreed with them |

## Frontend Modules (2)

| Module | Title | Route | Pages | Backend Modules |
| --- | --- | --- | --- | --- |
| `inventory` | Inventory | `/erp/inventory` | 20 | `inventory`, `receiving` |
| `purchasing` | Purchasing | `/erp/purchasing` | 10 | `purchasing`, `vendors` |
