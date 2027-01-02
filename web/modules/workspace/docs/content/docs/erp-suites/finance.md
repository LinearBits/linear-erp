---
sidebar_position: 5
---

# Finance & Accounting Suite

Double-entry general ledger, journals, AR/AP, bank reconciliation, cost centers, intercompany accounting, UBL 2.1 e-invoices, fixed assets, budgets, and tax zones.

## Backend Modules (4)

| Module | Title | Entities | Functions | Summary |
| --- | --- | --- | --- | --- |
| [`assets`](../linear-erp/backend/modules/assets.md) | Fixed Assets | 3 | 5 | Fixed asset register with depreciation schedules posted to the ledger |
| [`budgeting`](../linear-erp/backend/modules/budgeting.md) | Budget Planning | 1 | 4 | Budget lines per account and period, checked against actual spend |
| [`finance`](../linear-erp/backend/modules/finance.md) | Finance | 19 | 83 | Journal entries, including ones that repeat or reverse themselves, accounts receivable/payable, payments, transfers between own accounts, invoices and payments between the companies of one workspace, electronic invoices, bank reconciliation, budgets, opening balances, tax returns with their filing, payment and refund, and tax withheld from suppliers and by customers. |
| [`tax`](../linear-erp/backend/modules/tax.md) | Tax Engine | 3 | 0 | Tax rates and zones that price tax on sales, purchases and the till |

## Frontend Modules (4)

| Module | Title | Route | Pages | Backend Modules |
| --- | --- | --- | --- | --- |
| `assets` | Fixed assets | `/erp/assets` | 1 | `assets` |
| `budgeting` | Budgeting | `/erp/budgeting` | 5 | `budgeting`, `forecasting` |
| `finance` | Finance | `/erp/finance` | 36 | `accounting` |
| `tax` | Tax | `/erp/tax` | 1 | `tax` |
