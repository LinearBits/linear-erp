# ERP feature enhancement audit

The feature inventory comes from the 45 module declarations in `web/modules`. The four ledgers compare the current implementations with ERP revision `d8c81e6d`, before the cross-module enhancement work. Each ledger names the improvements and links to their regression evidence. Where two routes open the same feature, both entries refer to that implementation.

| Feature ledger | Modules | Page entries | Entity lists | Configured record actions |
|---|---:|---:|---:|---:|
| [Overview and workspace](feature-enhancements-overview-workspace.md) | 9 | 67 | 13 | 18 |
| [Automation and customers](feature-enhancements-automation-customers.md) | 9 | 29 | 21 | 18 |
| [Finance and operations](feature-enhancements-finance-operations.md) | 10 | 91 | 64 | 88 |
| [Sales and people](feature-enhancements-sales-people.md) | 17 | 78 | 69 | 98 |
| **Total** | **45** | **265** | **167** | **222** |

The page tables describe improvements specific to each workflow. The ledgers also cover record extensions, including customer loyalty, membership sales and booking stock selection, and named workflows inside pages. The [registry regression](../../web/apps/erp/components/ModuleEntityLists.test.tsx) exercises list paging, sharing and saved-view restoration using each real surface declaration. For each configured action it checks finding, previewing and copying the eligible action. The [detail-sheet regression](../../web/apps/erp/components/entityActionWhen.test.tsx) follows an eligible action from a record through confirmation.

The gift-card recognition screen submits the reviewed amount, count and currency. The server locks the eligible records and verifies those figures inside the posting transaction. [Posting implementation](../../backend/internal/modules/giftcards/service/service_reviewed_breakage.go) · [PostgreSQL concurrency and rollback tests](../../backend/internal/modules/giftcards/repository/reviewed_breakage_integration_test.go).
