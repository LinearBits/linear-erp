# Finance and operations feature coverage

The ten registered modules below expose 91 page entries, 64 entity lists and 88 record actions, plus one booking record extension. The comparison starts at ERP revision `d8c81e6d`. Each page entry names three changes and links its implementation and relevant regression cases. A case can exercise several behaviors. The two aging routes use the same report component with opposite document sides.

The [registry interaction suite](../../web/apps/erp/components/ModuleEntityLists.test.tsx) mounts each declared entity list and checks paging, sharing and saved-view restoration. It also passes every action descriptor to the review controls. Action availability in the full record sheet still follows the record state and the caller’s permissions. The [sheet](../../web/apps/erp/components/EntityTableSheets.tsx) passes eligible actions to [record details](../../web/apps/erp/components/EntityDetailBody.tsx). These checks use local fixtures and exercise the UI without submitting business transactions.

## Fixed assets

[Module declaration](../../web/modules/finance/assets/module.ts).

| Page | Enhancement 1 | Enhancement 2 | Enhancement 3 | Regression cases |
|---|---|---|---|---|
| [Overview · /erp/assets](../../web/modules/finance/assets/pages/AssetsHubPage.tsx) | Sort categories | Open assets by category | Export the visible categories | [AssetsHubPage L207](../../web/modules/finance/assets/pages/AssetsHubPage.test.tsx#L207) · [RegisterByType L39](../../web/modules/finance/assets/components/RegisterByType.test.tsx#L39) · [SchedulePanel L64](../../web/modules/finance/assets/components/SchedulePanel.test.tsx#L64) |

| Entity list | Enhancement 1 | Enhancement 2 | Enhancement 3 |
|---|---|---|---|
| Asset register (`/erp/assets/register`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |
| Asset categories (`/erp/assets/categories`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |
| Depreciation schedules (`/erp/assets/schedules`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |
| Depreciation entries (`/erp/assets/depreciation`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |

| Record | Eligible action | Enhancement 1 | Enhancement 2 | Enhancement 3 |
|---|---|---|---|---|
| Asset register | `acquire` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Asset register | `write-off` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Asset register | `sell` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Depreciation schedules | `activate` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Depreciation schedules | `post` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |

## Budgeting

[Module declaration](../../web/modules/finance/budgeting/module.ts).

| Page | Enhancement 1 | Enhancement 2 | Enhancement 3 | Regression cases |
|---|---|---|---|---|
| [Overview · /erp/budgeting](../../web/modules/finance/budgeting/pages/BudgetingHubPage.tsx) | Search listed budgets by name, year and status | Order by name or newest fiscal year | Export the filtered budget list | [BudgetingHubPage L140](../../web/modules/finance/budgeting/pages/BudgetingHubPage.test.tsx#L140) · [BudgetingHubPage L218](../../web/modules/finance/budgeting/pages/BudgetingHubPage.test.tsx#L218) |
| [Budget planner · /erp/budgeting/planner](../../web/modules/finance/budgeting/pages/BudgetPlannerPage.tsx) | Focus on a quarter | Preview the months affected by a fill | Fill blank months without overwriting existing values | [BudgetPlannerPage L117](../../web/modules/finance/budgeting/pages/BudgetPlannerPage.test.tsx#L117) |
| [Budget against actual · /erp/budgeting/budget-vs-actual](../../web/modules/finance/budgeting/pages/BudgetVsActualPage.tsx) | Select a budget | Isolate outstanding commitments | Sort and export matching variances | [BudgetVsActualPage L99](../../web/modules/finance/budgeting/pages/BudgetVsActualPage.test.tsx#L99) |
| [Replenishment plan · /erp/budgeting/replenishment](../../web/modules/finance/budgeting/pages/ReplenishmentPlanPage.tsx) | Filter suggestions | Export the visible needs | Draft visible selections while respecting sourcing holds | [ReplenishmentPlanPage L200](../../web/modules/finance/budgeting/pages/ReplenishmentPlanPage.test.tsx#L200) · [ReplenishmentPlanPage L213](../../web/modules/finance/budgeting/pages/ReplenishmentPlanPage.test.tsx#L213) |
| [Demand forecast · /erp/budgeting/forecast](../../web/modules/finance/budgeting/pages/ForecastOutlookPage.tsx) | Filter ended forecasts by misses | Export signed forecast errors | Review expiry before replacing published predictions | [ForecastOutlookPage L196](../../web/modules/finance/budgeting/pages/ForecastOutlookPage.test.tsx#L196) · [ForecastOutlookPage L215](../../web/modules/finance/budgeting/pages/ForecastOutlookPage.test.tsx#L215) · [ForecastOutlookPage L230](../../web/modules/finance/budgeting/pages/ForecastOutlookPage.test.tsx#L230) |

| Entity list | Enhancement 1 | Enhancement 2 | Enhancement 3 |
|---|---|---|---|
| Budgets (`/erp/budgeting/budgets`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |
| Budget lines (`/erp/budgeting/lines`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |
| Forecast models (`/erp/budgeting/forecast-models`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |
| Forecast predictions (`/erp/budgeting/forecast-predictions`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |

| Record | Eligible action | Enhancement 1 | Enhancement 2 | Enhancement 3 |
|---|---|---|---|---|
| Budgets | `approve` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Budgets | `close` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Budget lines | `approve` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Budget lines | `lock` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Forecast models | `train` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Forecast models | `publish` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |

## Finance

[Module declaration](../../web/modules/finance/finance/module.ts).

| Page | Enhancement 1 | Enhancement 2 | Enhancement 3 | Regression cases |
|---|---|---|---|---|
| [Overview · /erp/finance](../../web/modules/finance/finance/pages/FinanceDashboardPage.tsx) | Open a trend period in profit and loss | Rank recent postings by amount | Expand bills due in the next week | [workPages L245](../../web/modules/finance/finance/pages/workPages.test.tsx#L245) · [workPages L283](../../web/modules/finance/finance/pages/workPages.test.tsx#L283) · [workPages L304](../../web/modules/finance/finance/pages/workPages.test.tsx#L304) |
| [Financial statements · /erp/finance/statements](../../web/modules/finance/finance/pages/StatementsHubPage.tsx) | Choose a custom statement period | Find problem reports | Export comparable report headlines | [reportPages L354](../../web/modules/finance/finance/pages/reportPages.test.tsx#L354) · [reportPages L373](../../web/modules/finance/finance/pages/reportPages.test.tsx#L373) |
| [Accounts receivable · /erp/finance/receivables](../../web/modules/finance/finance/pages/ReceivablesPage.tsx) | Isolate credits | Filter payments | Review the matching balance before export | [openItemsPages L171](../../web/modules/finance/finance/pages/openItemsPages.test.tsx#L171) · [openItemsPages L178](../../web/modules/finance/finance/pages/openItemsPages.test.tsx#L178) · [openItemsPages L187](../../web/modules/finance/finance/pages/openItemsPages.test.tsx#L187) |
| [Accounts payable · /erp/finance/payables](../../web/modules/finance/finance/pages/PayablesPage.tsx) | Find bills without due dates | Review bills due in the next week | Export missing dates without inventing delinquency | [openItemsPages L140](../../web/modules/finance/finance/pages/openItemsPages.test.tsx#L140) · [openItemsPages L212](../../web/modules/finance/finance/pages/openItemsPages.test.tsx#L212) |
| [Collections · /erp/finance/collections](../../web/modules/finance/finance/pages/CollectionsPage.tsx) | Find an invoice | Filter follow-up status | Export the selected collection worklist | [CollectionsPage L209](../../web/modules/finance/finance/pages/CollectionsPage.test.tsx#L209) |
| [Enter a supplier bill · /erp/finance/read-bill](../../web/modules/finance/finance/pages/ReadBillPage.tsx) | Duplicate a bill line independently | Recalculate discounted line totals | Retry a failed attachment on the existing draft | [ReadBillPage L163](../../web/modules/finance/finance/pages/ReadBillPage.test.tsx#L163) · [ReadBillPage L175](../../web/modules/finance/finance/pages/ReadBillPage.test.tsx#L175) · [ReadBillPage L189](../../web/modules/finance/finance/pages/ReadBillPage.test.tsx#L189) |
| [Enter a supplier credit note · /erp/finance/supplier-credit](../../web/modules/finance/finance/pages/SupplierCreditPage.tsx) | Fill a share of the remaining credit | Show amounts above the available credit | Clear just the amounts | [SupplierCreditPage L70](../../web/modules/finance/finance/pages/SupplierCreditPage.test.tsx#L70) · [SupplierCreditPage L89](../../web/modules/finance/finance/pages/SupplierCreditPage.test.tsx#L89) · [SupplierCreditPage L111](../../web/modules/finance/finance/pages/SupplierCreditPage.test.tsx#L111) |
| [Bill matching · /erp/finance/bill-matching](../../web/modules/finance/finance/pages/BillMatchingPage.tsx) | Search bill references | Filter by matching verdict | Export visible bills | [BillMatchingPage L161](../../web/modules/finance/finance/pages/BillMatchingPage.test.tsx#L161) · [BillMatchingPage L180](../../web/modules/finance/finance/pages/BillMatchingPage.test.tsx#L180) |
| [Ledger review · /erp/finance/ledger-review](../../web/modules/finance/finance/pages/LedgerReviewPage.tsx) | Find accounts in either layout | Combine priority and reason filters | Export the matching journals | [LedgerReviewPage L162](../../web/modules/finance/finance/pages/LedgerReviewPage.test.tsx#L162) · [LedgerReviewPage L168](../../web/modules/finance/finance/pages/LedgerReviewPage.test.tsx#L168) · [LedgerReviewPage L185](../../web/modules/finance/finance/pages/LedgerReviewPage.test.tsx#L185) |
| [Receivables aging · /erp/finance/ar-aging](../../web/modules/finance/finance/pages/ArAgingPage.tsx) | Find a party by name | Isolate credit balances | Preserve the report date when opening outstanding items | [openItemsPages L336](../../web/modules/finance/finance/pages/openItemsPages.test.tsx#L336) · [openItemsPages L346](../../web/modules/finance/finance/pages/openItemsPages.test.tsx#L346) · [openItemsPages L361](../../web/modules/finance/finance/pages/openItemsPages.test.tsx#L361) |
| [Payables aging · /erp/finance/ap-aging](../../web/modules/finance/finance/pages/ApAgingPage.tsx) | Search supplier balances | Filter credit balances | Open historical balances in a read-only drilldown | [Supplier aging filters and drilldown](../../web/modules/finance/finance/pages/openItemsPages.test.tsx#L430) |
| [Profit and loss · /erp/finance/profit-loss](../../web/modules/finance/finance/pages/ProfitLossPage.tsx) | Compare monetary figures over periods | Show changes in margin in percentage points | Distinguish undefined margins on zero revenue | [reportPages L204](../../web/modules/finance/finance/pages/reportPages.test.tsx#L204) · [reportPages L221](../../web/modules/finance/finance/pages/reportPages.test.tsx#L221) |
| [Balance sheet · /erp/finance/balance-sheet](../../web/modules/finance/finance/pages/BalanceSheetPage.tsx) | Compare against a chosen day | Show monetary change from a zero base | Find accounts by name or code | [reportPages L267](../../web/modules/finance/finance/pages/reportPages.test.tsx#L267) · [reportPages L285](../../web/modules/finance/finance/pages/reportPages.test.tsx#L285) · [reportPages L296](../../web/modules/finance/finance/pages/reportPages.test.tsx#L296) |
| [Cash flow · /erp/finance/cash-flow](../../web/modules/finance/finance/pages/CashFlowPage.tsx) | Compare prior activity totals | Show amount changes by activity | Flag closing balances that fail to reconcile | [reportPages L232](../../web/modules/finance/finance/pages/reportPages.test.tsx#L232) · [reportPages L247](../../web/modules/finance/finance/pages/reportPages.test.tsx#L247) · [reportPages L254](../../web/modules/finance/finance/pages/reportPages.test.tsx#L254) |
| [Cash forecast · /erp/finance/cash-forecast](../../web/modules/finance/finance/pages/CashForecastPage.tsx) | Choose a forecast horizon | Filter expected cash flows | Keep whole-forecast totals visible while filtering | [CashForecastPage L162](../../web/modules/finance/finance/pages/CashForecastPage.test.tsx#L162) · [CashForecastPage L170](../../web/modules/finance/finance/pages/CashForecastPage.test.tsx#L170) · [CashForecastPage L176](../../web/modules/finance/finance/pages/CashForecastPage.test.tsx#L176) |
| [Account ledger · /erp/finance/account-ledger](../../web/modules/finance/finance/pages/AccountLedgerPage.tsx) | Find a journal | Limit postings to debit or credit | Retain original running balances in the filtered view | [reportPages L419](../../web/modules/finance/finance/pages/reportPages.test.tsx#L419) · [reportPages L436](../../web/modules/finance/finance/pages/reportPages.test.tsx#L436) |
| [Account tree · /erp/finance/chart-of-accounts](../../web/modules/finance/finance/pages/ChartOfAccountsTreePage.tsx) | Select account types | Filter balances by sign | Export matching balances at currency precision | [workPages L960](../../web/modules/finance/finance/pages/workPages.test.tsx#L960) |
| [Journal entry · /erp/finance/journal-entry](../../web/modules/finance/finance/pages/JournalEntryPage.tsx) | Duplicate a journal row | Undo a removal | Add the missing balancing debit or credit | [journalSchedules L123](../../web/modules/finance/finance/pages/journalSchedules.test.tsx#L123) |
| [Repeating journals · /erp/finance/recurring-journals](../../web/modules/finance/finance/pages/RecurringJournalsPage.tsx) | Filter by schedule issue | Distinguish overdue copies | Export the selected schedules | [RecurringJournalsPage L121](../../web/modules/finance/finance/pages/RecurringJournalsPage.test.tsx#L121) · [RecurringJournalsPage L136](../../web/modules/finance/finance/pages/RecurringJournalsPage.test.tsx#L136) |
| [Opening balances · /erp/finance/opening-balances](../../web/modules/finance/finance/pages/OpeningBalancesPage.tsx) | Undo an imported replacement | Choose a cutover preset | Export the opening-balance draft | [OpeningBalancesPage L215](../../web/modules/finance/finance/pages/OpeningBalancesPage.test.tsx#L215) · [OpeningBalancesPage L225](../../web/modules/finance/finance/pages/OpeningBalancesPage.test.tsx#L225) |
| [Period close · /erp/finance/period-close](../../web/modules/finance/finance/pages/PeriodClosePage.tsx) | Move between fiscal periods | Filter the close checklist | Export the selected checks | [workPages L437](../../web/modules/finance/finance/pages/workPages.test.tsx#L437) |
| [Expense approvals · /erp/finance/expense-board](../../web/modules/finance/finance/pages/ExpenseBoardPage.tsx) | Identify partial expense totals | Keep cached expenses visible after a failed refresh | Prevent decisions on unavailable or stale approvals | [ExpenseBoardPage L80](../../web/modules/finance/finance/pages/ExpenseBoardPage.test.tsx#L80) · [ExpenseBoardPage L96](../../web/modules/finance/finance/pages/ExpenseBoardPage.test.tsx#L96) · [ExpenseBoardPage L111](../../web/modules/finance/finance/pages/ExpenseBoardPage.test.tsx#L111) |
| [Currencies · /erp/finance/currencies](../../web/modules/finance/finance/pages/CurrencyPage.tsx) | Filter currency pairs by age | Inspect effective rates separately from future rates | Export effective rate history | [workPages L892](../../web/modules/finance/finance/pages/workPages.test.tsx#L892) |
| [Companies together · /erp/finance/companies-together](../../web/modules/finance/finance/pages/ConsolidatedPage.tsx) | Select companies by currency | Filter eliminations and total the visible accounts | Restore stored conversion rates and guard unapplied-rate exports | [reportPages L650](../../web/modules/finance/finance/pages/reportPages.test.tsx#L650) · [reportPages L658](../../web/modules/finance/finance/pages/reportPages.test.tsx#L658) · [reportPages L687](../../web/modules/finance/finance/pages/reportPages.test.tsx#L687) |
| [Between companies · /erp/finance/between-companies](../../web/modules/finance/finance/pages/BetweenCompaniesPage.tsx) | Hide a refused company snapshot | Block payment drafts on stale invoice choices | Recheck source and destination accounts after refresh | [BetweenCompaniesPage L143](../../web/modules/finance/finance/pages/BetweenCompaniesPage.test.tsx#L143) · [BetweenCompaniesPage L169](../../web/modules/finance/finance/pages/BetweenCompaniesPage.test.tsx#L169) · [BetweenCompaniesPage L176](../../web/modules/finance/finance/pages/BetweenCompaniesPage.test.tsx#L176) |
| [Profit by cost center · /erp/finance/cost-center-spend](../../web/modules/finance/finance/pages/CostCenterProfitPage.tsx) | Review direct postings separately | Isolate losses | Keep the full-company total beside the subset | [reportPages L478](../../web/modules/finance/finance/pages/reportPages.test.tsx#L478) |
| [Where sales and stock are booked · /erp/finance/cost-center-defaults](../../web/modules/finance/finance/pages/CostCenterDefaultsPage.tsx) | Find an assigned center | Filter unassigned tills | Undo a verified assignment | [workPages L932](../../web/modules/finance/finance/pages/workPages.test.tsx#L932) |
| [Bank reconciliation · /erp/finance/bank-reconciliation](../../web/modules/finance/finance/pages/BankReconciliationPage.tsx) | Search statement details | Find a matched journal | Limit bulk suggestions to visible editable lines | [BankReconciliationPage L286](../../web/modules/finance/finance/pages/BankReconciliationPage.test.tsx#L286) · [BankReconciliationPage L318](../../web/modules/finance/finance/pages/BankReconciliationPage.test.tsx#L318) |
| [Sign off a statement · /erp/finance/bank-sign-off](../../web/modules/finance/finance/pages/BankSignOffPage.tsx) | Filter outstanding lines | Preserve the statement totals across filters | Clear sign-off balances on a statement change | [BankSignOffPage L136](../../web/modules/finance/finance/pages/BankSignOffPage.test.tsx#L136) · [BankSignOffPage L152](../../web/modules/finance/finance/pages/BankSignOffPage.test.tsx#L152) |
| [Tax compliance · /erp/finance/tax-compliance](../../web/modules/finance/finance/pages/TaxCompliancePage.tsx) | Extend the filing calendar | Search periods by date | Filter by filing status | [workPages L818](../../web/modules/finance/finance/pages/workPages.test.tsx#L818) |
| [Withholding tax · /erp/finance/withholding-tax](../../web/modules/finance/finance/pages/WithholdingTaxPage.tsx) | Find withholding certificates | Filter reversals | Export matching rows | [WithholdingTaxPage L84](../../web/modules/finance/finance/pages/WithholdingTaxPage.test.tsx#L84) |
| [Billing history · /erp/finance/billing-history](../../web/modules/finance/finance/pages/BillingHistoryPage.tsx) | Filter the displayed invoice page | Export matching invoices | Distinguish missing balances from zero due | [workPages L1013](../../web/modules/finance/finance/pages/workPages.test.tsx#L1013) |
| [Trial balance · /erp/finance/trial-balance](../../web/modules/finance/finance/pages/TrialBalancePage.tsx) | Filter by account | Limit to debit or credit balances | Export the visible amount | [TrialBalancePage L101](../../web/modules/finance/finance/pages/TrialBalancePage.test.tsx#L101) · [TrialBalancePage L108](../../web/modules/finance/finance/pages/TrialBalancePage.test.tsx#L108) · [TrialBalancePage L116](../../web/modules/finance/finance/pages/TrialBalancePage.test.tsx#L116) |
| [Record payment · /erp/finance/record-payment](../../web/modules/finance/finance/pages/RecordPaymentPage.tsx) | Fill the full open balance | Fill a half payment at document currency precision | Validate the payment date before allocation | [TransferMoneyPage L246](../../web/modules/finance/finance/pages/TransferMoneyPage.test.tsx#L246) · [TransferMoneyPage L257](../../web/modules/finance/finance/pages/TransferMoneyPage.test.tsx#L257) · [TransferMoneyPage L269](../../web/modules/finance/finance/pages/TransferMoneyPage.test.tsx#L269) |
| [Transfer money · /erp/finance/transfer-money](../../web/modules/finance/finance/pages/TransferMoneyPage.tsx) | Calculate the arrival amount | Inspect the exchange rate excluding fees | Reverse currencies while clearing prior amounts | [TransferMoneyPage L123](../../web/modules/finance/finance/pages/TransferMoneyPage.test.tsx#L123) · [TransferMoneyPage L143](../../web/modules/finance/finance/pages/TransferMoneyPage.test.tsx#L143) · [TransferMoneyPage L157](../../web/modules/finance/finance/pages/TransferMoneyPage.test.tsx#L157) |
| [Generate tax return · /erp/finance/generate-tax-return](../../web/modules/finance/finance/pages/GenerateTaxReturnPage.tsx) | Preview the inclusive period | Select a completed period | Clear an optional deadline before drafting | [formPages L508](../../web/modules/finance/finance/pages/formPages.test.tsx#L508) · [formPages L523](../../web/modules/finance/finance/pages/formPages.test.tsx#L523) |

| Entity list | Enhancement 1 | Enhancement 2 | Enhancement 3 |
|---|---|---|---|
| Chart of accounts (`/erp/finance/accounts`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |
| Journals (`/erp/finance/journals`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |
| General ledger (`/erp/finance/ledger`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |
| Payments (`/erp/finance/payments`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |
| Transfers (`/erp/finance/transfers`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |
| Signed-off statements (`/erp/finance/bank-sign-offs`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |
| Bank rules (`/erp/finance/bank-rules`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |
| Supplier bills (`/erp/finance/bills`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |
| Supplier credit notes (`/erp/finance/supplier-credits`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |
| Expenses (`/erp/finance/expenses`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |
| Cost centers (`/erp/finance/cost-centers`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |
| Currency catalog (`/erp/finance/currency-catalog`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |
| Exchange rates (`/erp/finance/exchange-rates`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |
| Fiscal periods (`/erp/finance/fiscal-periods`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |
| Tax returns (`/erp/finance/tax-returns`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |
| Tax payments (`/erp/finance/tax-payments`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |
| Tax entries (`/erp/finance/tax-entries`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |
| Withholding types (`/erp/finance/withholding-types`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |

| Record | Eligible action | Enhancement 1 | Enhancement 2 | Enhancement 3 |
|---|---|---|---|---|
| Journals | `post` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Journals | `reverse` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Journals | `repeat` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Journals | `stop-repeat` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Journals | `reverse-later` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Payments | `complete` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Payments | `cancel` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Payments | `void` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Transfers | `void` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Signed-off statements | `reopen` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Supplier bills | `issue` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Supplier bills | `cost-center` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Supplier bills | `cancel` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Supplier credit notes | `issue` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Supplier credit notes | `apply` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Supplier credit notes | `cancel` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Expenses | `submit` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Expenses | `approve` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Expenses | `reject` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Expenses | `pay` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Expenses | `cancel` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Expenses | `cancel-booked` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Fiscal periods | `close` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Fiscal periods | `reopen` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Fiscal periods | `lock` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Tax returns | `submit` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Tax returns | `approve` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Tax returns | `reopen` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Tax payments | `take-back` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |

## Purchasing

[Module declaration](../../web/modules/finance/purchasing/module.ts).

| Page | Enhancement 1 | Enhancement 2 | Enhancement 3 | Regression cases |
|---|---|---|---|---|
| [Purchasing · /erp/purchasing](../../web/modules/finance/purchasing/pages/ProcurementHubPage.tsx) | Filter orders by stage | Filter by delivery timing | Export the visible orders with permitted supplier fields | [ProcurementHubPage L144](../../web/modules/finance/purchasing/pages/ProcurementHubPage.test.tsx#L144) · [ProcurementHubPage L175](../../web/modules/finance/purchasing/pages/ProcurementHubPage.test.tsx#L175) · [ProcurementHubPage L187](../../web/modules/finance/purchasing/pages/ProcurementHubPage.test.tsx#L187) |
| [New purchase order · /erp/purchasing/new-order](../../web/modules/finance/purchasing/pages/NewPurchaseOrderPage.tsx) | Duplicate a draft line | Focus the next incomplete field after selecting a variant | Restore only a listed supplier price | [NewPurchaseOrderPage L60](../../web/modules/finance/purchasing/pages/NewPurchaseOrderPage.test.tsx#L60) · [NewPurchaseOrderPage L86](../../web/modules/finance/purchasing/pages/NewPurchaseOrderPage.test.tsx#L86) · [NewPurchaseOrderPage L126](../../web/modules/finance/purchasing/pages/NewPurchaseOrderPage.test.tsx#L126) |
| [Purchase order · /erp/purchasing/order](../../web/modules/finance/purchasing/pages/PurchaseOrderPage.tsx) | Search line descriptions, products and variants | Isolate lines still to receive | Review remaining quantity in units or packs | [PurchaseOrderPage L164](../../web/modules/finance/purchasing/pages/PurchaseOrderPage.test.tsx#L164) |
| [Reorder suggestions · /erp/purchasing/reorder](../../web/modules/finance/purchasing/pages/ReorderPage.tsx) | Find supplier groups | Select their uncovered products together | Preview stock including inbound quantities and selected packs | [ReorderPage L124](../../web/modules/finance/purchasing/pages/ReorderPage.test.tsx#L124) · [ReorderPage L152](../../web/modules/finance/purchasing/pages/ReorderPage.test.tsx#L152) · [ReorderPage L167](../../web/modules/finance/purchasing/pages/ReorderPage.test.tsx#L167) |
| [New purchase request · /erp/purchasing/new-request](../../web/modules/finance/purchasing/pages/NewRequestPage.tsx) | Reject invalid requested quantities | Combine duplicate products | Choose a deadline on the company calendar | [RequestPages L230](../../web/modules/finance/purchasing/pages/RequestPages.test.tsx#L230) · [RequestPages L269](../../web/modules/finance/purchasing/pages/RequestPages.test.tsx#L269) |
| [Purchase request · /erp/purchasing/request](../../web/modules/finance/purchasing/pages/RequestPage.tsx) | Select waiting lines for a common supplier | Recover split orders after a retry | Keep created orders accessible after refresh fails | [RequestPages L101](../../web/modules/finance/purchasing/pages/RequestPages.test.tsx#L101) · [RequestPages L131](../../web/modules/finance/purchasing/pages/RequestPages.test.tsx#L131) |
| [Supplier scorecards · /erp/purchasing/scorecards](../../web/modules/finance/purchasing/pages/VendorScorecardsPage.tsx) | Combine supplier grade and risk filters | Compare two suppliers across filters | Exclude unavailable measures from the comparison | [VendorScorecardsPage L140](../../web/modules/finance/purchasing/pages/VendorScorecardsPage.test.tsx#L140) · [VendorScorecardsPage L153](../../web/modules/finance/purchasing/pages/VendorScorecardsPage.test.tsx#L153) · [VendorScorecardsPage L175](../../web/modules/finance/purchasing/pages/VendorScorecardsPage.test.tsx#L175) |
| [New request for quotation · /erp/purchasing/new-rfq](../../web/modules/finance/purchasing/pages/NewRfqPage.tsx) | Choose active product suppliers | Set a deadline using the company calendar | Combine duplicate product lines and undo the change | [NewRfqPage L61](../../web/modules/finance/purchasing/pages/NewRfqPage.test.tsx#L61) · [NewRfqPage L86](../../web/modules/finance/purchasing/pages/NewRfqPage.test.tsx#L86) · [NewRfqPage L108](../../web/modules/finance/purchasing/pages/NewRfqPage.test.tsx#L108) |
| [Compare quotes · /erp/purchasing/rfqs/:id](../../web/modules/finance/purchasing/pages/RfqComparePage.tsx) | Rank complete current quotes by price | Rank by lead time | See quote differences and supplier notes | [RfqComparePage L151](../../web/modules/finance/purchasing/pages/RfqComparePage.test.tsx#L151) |
| [Supplier · /erp/purchasing/suppliers/:id](../../web/modules/finance/purchasing/pages/SupplierOverviewPage.tsx) | Search beyond the initial order page | Isolate late deliveries | Open receiving for the selected eligible order | [SupplierOrders L51](../../web/modules/finance/purchasing/components/SupplierOrders.test.tsx#L51) · [SupplierOrders L71](../../web/modules/finance/purchasing/components/SupplierOrders.test.tsx#L71) |

| Entity list | Enhancement 1 | Enhancement 2 | Enhancement 3 |
|---|---|---|---|
| Suppliers (`/erp/purchasing/suppliers`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |
| Purchase orders (`/erp/purchasing/orders`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |
| Supplier contracts (`/erp/purchasing/contracts`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |
| Supplier prices (`/erp/purchasing/supplier-prices`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |
| Purchase requests (`/erp/purchasing/requests`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |
| Requests for quotation (`/erp/purchasing/rfqs`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |
| Supplier quotations (`/erp/purchasing/quotations`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |

| Record | Eligible action | Enhancement 1 | Enhancement 2 | Enhancement 3 |
|---|---|---|---|---|
| Suppliers | `activate` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Suppliers | `suspend` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Purchase orders | `submit` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Purchase orders | `approve` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Purchase orders | `send` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Purchase orders | `close` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Purchase orders | `cancel` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Purchase orders | `cancel-approved` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Purchase requests | `decline` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Purchase requests | `cancel` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Purchase requests | `reopen` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Requests for quotation | `send` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Requests for quotation | `cancel` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Supplier quotations | `award` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |

## Tax

[Module declaration](../../web/modules/finance/tax/module.ts).

| Page | Enhancement 1 | Enhancement 2 | Enhancement 3 | Regression cases |
|---|---|---|---|---|
| [Overview · /erp/tax](../../web/modules/finance/tax/pages/TaxHubPage.tsx) | Compare tax zones | Calculate inclusive or exclusive quotes | Copy the calculated quote | [TaxHubPage L129](../../web/modules/finance/tax/pages/TaxHubPage.test.tsx#L129) · [TaxHubPage L152](../../web/modules/finance/tax/pages/TaxHubPage.test.tsx#L152) |

| Entity list | Enhancement 1 | Enhancement 2 | Enhancement 3 |
|---|---|---|---|
| Tax rates (`/erp/tax/rates`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |
| Tax zones (`/erp/tax/zones`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |

## Catalog

[Module declaration](../../web/modules/operations/catalog/module.ts).

| Page | Enhancement 1 | Enhancement 2 | Enhancement 3 | Regression cases |
|---|---|---|---|---|
| [Catalog · /erp/catalog](../../web/modules/operations/catalog/pages/CatalogHubPage.tsx) | Filter products by till availability | Filter by tracking | Open category and low-stock worklists from summary counts | [CatalogHubPage L131](../../web/modules/operations/catalog/pages/CatalogHubPage.test.tsx#L131) · [CatalogHubPage L144](../../web/modules/operations/catalog/pages/CatalogHubPage.test.tsx#L144) · [CatalogHubPage L162](../../web/modules/operations/catalog/pages/CatalogHubPage.test.tsx#L162) |
| [Product · /erp/catalog/products/:id](../../web/modules/operations/catalog/pages/ProductDetailPage.tsx) | Preview unit profit without saving | Calculate the price for a target margin | Focus price history on a product or variant | [ProductDetailPage L216](../../web/modules/operations/catalog/pages/ProductDetailPage.test.tsx#L216) · [ProductDetailPage L232](../../web/modules/operations/catalog/pages/ProductDetailPage.test.tsx#L232) |
| [Labels · /erp/catalog/labels](../../web/modules/operations/catalog/pages/LabelsPage.tsx) | Add only visible products to the print queue | Sort the queue | Undo removal with the original copy count | [LabelsPage L112](../../web/modules/operations/catalog/pages/LabelsPage.test.tsx#L112) · [LabelsPage L131](../../web/modules/operations/catalog/pages/LabelsPage.test.tsx#L131) |
| [Generate variants · /erp/catalog/generate-variants](../../web/modules/operations/catalog/pages/VariantGeneratorPage.tsx) | Find existing combinations across pages | Select visible combinations only | Retry failed combinations | [VariantGeneratorPage L134](../../web/modules/operations/catalog/pages/VariantGeneratorPage.test.tsx#L134) · [VariantGeneratorPage L163](../../web/modules/operations/catalog/pages/VariantGeneratorPage.test.tsx#L163) · [VariantGeneratorPage L174](../../web/modules/operations/catalog/pages/VariantGeneratorPage.test.tsx#L174) |
| [Attribute templates · /erp/catalog/attribute-templates](../../web/modules/operations/catalog/pages/AttributeTemplatesPage.tsx) | Find templates by included values | Create a selected subset in template order | Retry just the remaining templates | [AttributeTemplatesPage L80](../../web/modules/operations/catalog/pages/AttributeTemplatesPage.test.tsx#L80) · [AttributeTemplatesPage L99](../../web/modules/operations/catalog/pages/AttributeTemplatesPage.test.tsx#L99) · [AttributeTemplatesPage L118](../../web/modules/operations/catalog/pages/AttributeTemplatesPage.test.tsx#L118) |
| [Attribute values · /erp/catalog/attribute-values](../../web/modules/operations/catalog/pages/AttributeValuesPage.tsx) | Reorder attribute values | Edit a value color | Restore the last removed value | [AttributeValuesPage L73](../../web/modules/operations/catalog/pages/AttributeValuesPage.test.tsx#L73) · [AttributeValuesPage L106](../../web/modules/operations/catalog/pages/AttributeValuesPage.test.tsx#L106) · [AttributeValuesPage L121](../../web/modules/operations/catalog/pages/AttributeValuesPage.test.tsx#L121) |
| [Import products · /erp/catalog/import](../../web/modules/operations/catalog/pages/ProductImportPage.tsx) | Reject competing column mappings | Filter import outcomes by SKU and status | Download matching results | [ProductImportPage L42](../../web/modules/operations/catalog/pages/ProductImportPage.test.tsx#L42) · [ProductImportPage L67](../../web/modules/operations/catalog/pages/ProductImportPage.test.tsx#L67) · [ProductImportPage L94](../../web/modules/operations/catalog/pages/ProductImportPage.test.tsx#L94) |
| [Import variants · /erp/catalog/variant-import](../../web/modules/operations/catalog/pages/VariantImportPage.tsx) | Load a variant CSV file | Filter its preview independently of the import payload | Download the import outcome report | [VariantImportPage L79](../../web/modules/operations/catalog/pages/VariantImportPage.test.tsx#L79) |

| Entity list | Enhancement 1 | Enhancement 2 | Enhancement 3 |
|---|---|---|---|
| Products (`/erp/catalog/products`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |
| Variants (`/erp/catalog/variants`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |
| Categories (`/erp/catalog/categories`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |
| Brands (`/erp/catalog/brands`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |
| Units of measure (`/erp/catalog/units`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |
| Attributes (`/erp/catalog/attributes`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |
| Package types (`/erp/catalog/packages`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |

## Events

[Module declaration](../../web/modules/operations/events/module.ts).

| Page | Enhancement 1 | Enhancement 2 | Enhancement 3 | Regression cases |
|---|---|---|---|---|
| [Box office · /erp/events/box-office](../../web/modules/operations/events/pages/BoxOfficePage.tsx) | Find events by code or venue | Filter event status | Open the selected event record | [BoxOfficePage L147](../../web/modules/operations/events/pages/BoxOfficePage.test.tsx#L147) · [BoxOfficePage L171](../../web/modules/operations/events/pages/BoxOfficePage.test.tsx#L171) · [BoxOfficePage L196](../../web/modules/operations/events/pages/BoxOfficePage.test.tsx#L196) |

| Entity list | Enhancement 1 | Enhancement 2 | Enhancement 3 |
|---|---|---|---|
| Events (`/erp/events/events`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |
| Sessions (`/erp/events/sessions`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |
| Ticket types (`/erp/events/ticket-types`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |
| Issued tickets (`/erp/events/tickets`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |

| Record | Eligible action | Enhancement 1 | Enhancement 2 | Enhancement 3 |
|---|---|---|---|---|
| Events | `schedule` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Events | `publish` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Events | `start` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Events | `complete` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Events | `cancel` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Sessions | `start` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Sessions | `finish` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Sessions | `cancel` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Ticket types | `adjust-places` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Issued tickets | `check-in` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Issued tickets | `void` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |

## Inventory

[Module declaration](../../web/modules/operations/inventory/module.ts).

| Page | Enhancement 1 | Enhancement 2 | Enhancement 3 | Regression cases |
|---|---|---|---|---|
| [Inventory · /erp/inventory](../../web/modules/operations/inventory/pages/InventoryDashboardPage.tsx) | Open movement records directly | Review actionable stock shortages | Restrict movements and warehouses to the available scope | [insightPages L580](../../web/modules/operations/inventory/pages/insightPages.test.tsx#L580) · [insightPages L614](../../web/modules/operations/inventory/pages/insightPages.test.tsx#L614) · [insightPages L626](../../web/modules/operations/inventory/pages/insightPages.test.tsx#L626) |
| [Stock by warehouse · /erp/inventory/matrix](../../web/modules/operations/inventory/pages/StockMatrixPage.tsx) | Focus on a single warehouse | Open movements for a selected cell | Handle mixed units without misleading totals | [insightPages L744](../../web/modules/operations/inventory/pages/insightPages.test.tsx#L744) · [insightPages L758](../../web/modules/operations/inventory/pages/insightPages.test.tsx#L758) · [insightPages L778](../../web/modules/operations/inventory/pages/insightPages.test.tsx#L778) |
| [Warehouses at a glance · /erp/inventory/warehouse-overview](../../web/modules/operations/inventory/pages/WarehouseOverviewPage.tsx) | Filter warehouse locations | Find reserved stock | Retain negative stock when filtering | [insightPages L1009](../../web/modules/operations/inventory/pages/insightPages.test.tsx#L1009) · [insightPages L1018](../../web/modules/operations/inventory/pages/insightPages.test.tsx#L1018) · [insightPages L1031](../../web/modules/operations/inventory/pages/insightPages.test.tsx#L1031) |
| [Stock flow · /erp/inventory/flow](../../web/modules/operations/inventory/pages/MovementFlowPage.tsx) | Choose inbound or outbound movements | Filter by movement type | Carry the selection into the ledger link | [insightPages L1120](../../web/modules/operations/inventory/pages/insightPages.test.tsx#L1120) · [insightPages L1127](../../web/modules/operations/inventory/pages/insightPages.test.tsx#L1127) |
| [Adjust stock · /erp/inventory/adjust](../../web/modules/operations/inventory/pages/AdjustStockPage.tsx) | Open a scoped adjustment | Preview resulting stock on hand | Preview opening stock value before posting | [stockForms L216](../../web/modules/operations/inventory/pages/stockForms.test.tsx#L216) · [stockForms L234](../../web/modules/operations/inventory/pages/stockForms.test.tsx#L234) |
| [Make items · /erp/inventory/make](../../web/modules/operations/inventory/pages/MakeItemsPage.tsx) | Filter assemblies ready to make | Search production history | Fill the achievable quantity from a fresh plan | [MakeItemsPage L127](../../web/modules/operations/inventory/pages/MakeItemsPage.test.tsx#L127) · [MakeItemsPage L145](../../web/modules/operations/inventory/pages/MakeItemsPage.test.tsx#L145) |
| [New transfer · /erp/inventory/new-transfer](../../web/modules/operations/inventory/pages/NewTransferPage.tsx) | Find transfer items without losing the selection | Fill stock remaining after other lines | Clear the old quantity when replacing a selected item | [stockForms L427](../../web/modules/operations/inventory/pages/stockForms.test.tsx#L427) · [stockForms L459](../../web/modules/operations/inventory/pages/stockForms.test.tsx#L459) |
| [Count stock · /erp/inventory/count](../../web/modules/operations/inventory/pages/CountStartPage.tsx) | Find counts by bin | Limit open counts to the selected warehouse | Guard an edited count scope when resuming a different count | [countPages L302](../../web/modules/operations/inventory/pages/countPages.test.tsx#L302) · [countPages L314](../../web/modules/operations/inventory/pages/countPages.test.tsx#L314) |
| [Count sheet · /erp/inventory/count/:id](../../web/modules/operations/inventory/pages/CountSheetPage.tsx) | Locate a line by scanned barcode | Jump to the next uncounted item across render windows | Isolate invalid count entries without exposing blind counts | [countPages L350](../../web/modules/operations/inventory/pages/countPages.test.tsx#L350) · [countPages L377](../../web/modules/operations/inventory/pages/countPages.test.tsx#L377) · [countPages L391](../../web/modules/operations/inventory/pages/countPages.test.tsx#L391) |
| [Stock count · /erp/inventory/counts/:id](../../web/modules/operations/inventory/pages/CountReviewPage.tsx) | Filter shortages and surpluses | Find uncounted items and serial discrepancies | Search count lines independently of the approval total | [countPages L326](../../web/modules/operations/inventory/pages/countPages.test.tsx#L326) · [countReview L26](../../web/modules/operations/inventory/lib/countReview.test.ts#L26) |
| [Expiry · /erp/inventory/expiry](../../web/modules/operations/inventory/pages/BatchExpiryPage.tsx) | Browse batches beyond the initial display limit | Combine held-stock and SKU criteria | Review distinct expiry horizons without omitting near-term lots | [insightPages L1165](../../web/modules/operations/inventory/pages/insightPages.test.tsx#L1165) · [insightPages L1188](../../web/modules/operations/inventory/pages/insightPages.test.tsx#L1188) |
| [Trace a batch · /erp/inventory/batch-trace](../../web/modules/operations/inventory/pages/BatchTracePage.tsx) | Combine movement type with party and document search | Page through matching lots | Isolate outbound customer shipments | [BatchTracePage L143](../../web/modules/operations/inventory/pages/BatchTracePage.test.tsx#L143) · [BatchTracePage L181](../../web/modules/operations/inventory/pages/BatchTracePage.test.tsx#L181) · [BatchTracePage L212](../../web/modules/operations/inventory/pages/BatchTracePage.test.tsx#L212) |
| [Trace a serial number · /erp/inventory/serial-trace](../../web/modules/operations/inventory/pages/SerialTracePage.tsx) | Open the linked batch | Filter serial history by warehouse | Search transaction documents | [insightPages L1900](../../web/modules/operations/inventory/pages/insightPages.test.tsx#L1900) |
| [Low stock · /erp/inventory/low-stock](../../web/modules/operations/inventory/pages/LowStockPage.tsx) | Search by SKU | Select a warehouse | Export the visible reorder list | [insightPages L1259](../../web/modules/operations/inventory/pages/insightPages.test.tsx#L1259) |
| [Receive an order · /erp/inventory/receive](../../web/modules/operations/inventory/pages/ReceiveOrderPage.tsx) | Review projected remaining quantities | See overages before posting | Open the returned supplier bill | [stockForms L576](../../web/modules/operations/inventory/pages/stockForms.test.tsx#L576) · [stockForms L599](../../web/modules/operations/inventory/pages/stockForms.test.tsx#L599) · [stockForms L620](../../web/modules/operations/inventory/pages/stockForms.test.tsx#L620) |
| [Receive without an order · /erp/inventory/quick-receive](../../web/modules/operations/inventory/pages/QuickReceivePage.tsx) | Duplicate an item without its old quantity | Restore a removed receiving line | Open the posted receipt or bill | [stockForms L743](../../web/modules/operations/inventory/pages/stockForms.test.tsx#L743) |
| [Return to supplier · /erp/inventory/return-to-supplier](../../web/modules/operations/inventory/pages/ReturnToSupplierPage.tsx) | Fill still-held quantities | Select only available serials | Keep return drafts tied to their own receipt | [ReturnToSupplierPage L99](../../web/modules/operations/inventory/pages/ReturnToSupplierPage.test.tsx#L99) · [ReturnToSupplierPage L125](../../web/modules/operations/inventory/pages/ReturnToSupplierPage.test.tsx#L125) |
| [Landed costs · /erp/inventory/landed-costs](../../web/modules/operations/inventory/pages/LandedCostPage.tsx) | Find allocations by supplier bill | Filter allocation status | Preview receipt costs with duplicate-bill acknowledgement | [insightPages L1660](../../web/modules/operations/inventory/pages/insightPages.test.tsx#L1660) · [insightPages L1674](../../web/modules/operations/inventory/pages/insightPages.test.tsx#L1674) · [insightPages L1697](../../web/modules/operations/inventory/pages/insightPages.test.tsx#L1697) |
| [Stock valuation · /erp/inventory/valuation](../../web/modules/operations/inventory/pages/ValuationReportPage.tsx) | Distinguish free stock from missing costs | See unit rates to four decimals | Follow the same product across warehouses | [insightPages L1351](../../web/modules/operations/inventory/pages/insightPages.test.tsx#L1351) · [insightPages L1385](../../web/modules/operations/inventory/pages/insightPages.test.tsx#L1385) · [insightPages L1433](../../web/modules/operations/inventory/pages/insightPages.test.tsx#L1433) |
| [Cost of goods sold · /erp/inventory/cogs](../../web/modules/operations/inventory/pages/CogsReportPage.tsx) | Compare product COGS against the full server total | Toggle a category from its breakdown | Isolate returns and zero-unit adjustments | [insightPages L1516](../../web/modules/operations/inventory/pages/insightPages.test.tsx#L1516) · [insightPages L1534](../../web/modules/operations/inventory/pages/insightPages.test.tsx#L1534) · [insightPages L1545](../../web/modules/operations/inventory/pages/insightPages.test.tsx#L1545) |

| Entity list | Enhancement 1 | Enhancement 2 | Enhancement 3 |
|---|---|---|---|
| Stock on hand (`/erp/inventory/stock`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |
| Stock movements (`/erp/inventory/movements`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |
| Adjustments (`/erp/inventory/adjustments`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |
| Levels and bins (`/erp/inventory/levels`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |
| Stock transfers (`/erp/inventory/transfers`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |
| Transfer lines (`/erp/inventory/transfer-items`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |
| Stock reservations (`/erp/inventory/reservations`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |
| Stock counts (`/erp/inventory/counts`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |
| Warehouses (`/erp/inventory/warehouses`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |
| Goods receipts (`/erp/inventory/receipts`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |
| Batches (`/erp/inventory/batches`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |
| Serial numbers (`/erp/inventory/serials`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |

| Record | Eligible action | Enhancement 1 | Enhancement 2 | Enhancement 3 |
|---|---|---|---|---|
| Stock on hand | `reserve` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Stock transfers | `ship` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Stock transfers | `receive` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Stock transfers | `cancel` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Stock reservations | `release` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Stock counts | `continue-counting` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Stock counts | `review-lines` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Stock counts | `approve` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Stock counts | `cancel` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Goods receipts | `return-to-supplier` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Batches | `trace` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Batches | `hold` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Batches | `release` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |

### Booking stock selection

| Record extension | Enhancement 1 | Enhancement 2 | Enhancement 3 | Regression |
|---|---|---|---|---|
| [Pick unit and bill](../../web/modules/operations/inventory/components/AppointmentUnitsAction.tsx) (`Appointment/appointment-unit-pick`) | Preview the appointment, billing outcome, warehouse and selected stock before posting | Reset to automatic allocation and undo the reset | Copy the reviewed stock allocation | [AppointmentUnitsAction.test.tsx](../../web/modules/operations/inventory/components/AppointmentUnitsAction.test.tsx) |

## Operations

[Module declaration](../../web/modules/operations/operations/module.ts).

| Page | Enhancement 1 | Enhancement 2 | Enhancement 3 | Regression cases |
|---|---|---|---|---|
| [Overview · /erp/operations](../../web/modules/operations/operations/pages/OperationsHubPage.tsx) | Open recent imports directly | Open approval details | Filter recent exceptions | [OperationsHubPage L115](../../web/modules/operations/operations/pages/OperationsHubPage.test.tsx#L115) · [OperationsHubPage L131](../../web/modules/operations/operations/pages/OperationsHubPage.test.tsx#L131) · [OperationsHubPage L160](../../web/modules/operations/operations/pages/OperationsHubPage.test.tsx#L160) |
| [Approvals inbox · /erp/operations/inbox](../../web/modules/operations/operations/pages/ApprovalsInboxPage.tsx) | Search approvals by text | Filter by stage | Rank pending items by deadline | [ApprovalsInboxPage L359](../../web/modules/operations/operations/pages/ApprovalsInboxPage.test.tsx#L359) · [ApprovalsInboxPage L379](../../web/modules/operations/operations/pages/ApprovalsInboxPage.test.tsx#L379) |
| [Import wizard · /erp/operations/import-wizard](../../web/modules/operations/operations/pages/ImportWizardPage.tsx) | Inspect different source rows before upload | Identify local validation problems | Prevent duplicate source-column assignments | [ImportWizardPage L93](../../web/modules/operations/operations/pages/ImportWizardPage.test.tsx#L93) · [ImportWizardPage L113](../../web/modules/operations/operations/pages/ImportWizardPage.test.tsx#L113) · [ImportWizardPage L124](../../web/modules/operations/operations/pages/ImportWizardPage.test.tsx#L124) |
| [Import monitor · /erp/operations/import-monitor](../../web/modules/operations/operations/pages/ImportMonitorPage.tsx) | Find an import file | Filter by result or undo eligibility | Export selected runs | [ImportMonitorPage L115](../../web/modules/operations/operations/pages/ImportMonitorPage.test.tsx#L115) |
| [Export data · /erp/operations/export](../../web/modules/operations/operations/pages/ExportCenterPage.tsx) | Search export columns | Reorder selected columns across searches | Carry builder filters into JSON export | [ExportCenterPage L144](../../web/modules/operations/operations/pages/ExportCenterPage.test.tsx#L144) · [ExportCenterPage L163](../../web/modules/operations/operations/pages/ExportCenterPage.test.tsx#L163) |

| Entity list | Enhancement 1 | Enhancement 2 | Enhancement 3 |
|---|---|---|---|
| Approvals (`/erp/operations/approvals`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |
| Import history (`/erp/operations/imports`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |

| Record | Eligible action | Enhancement 1 | Enhancement 2 | Enhancement 3 |
|---|---|---|---|---|
| Approvals | `approve` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Approvals | `reject` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Approvals | `withdraw` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Import history | `undo` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |

## Support

[Module declaration](../../web/modules/operations/support/module.ts).

| Page | Enhancement 1 | Enhancement 2 | Enhancement 3 | Regression cases |
|---|---|---|---|---|
| [Support desk · /erp/support](../../web/modules/operations/support/pages/SupportDeskPage.tsx) | Find tickets by subject | Filter by priority | Isolate assigned or unassigned tickets | [SupportDeskPage L88](../../web/modules/operations/support/pages/SupportDeskPage.test.tsx#L88) |
| [Queue · /erp/support/queue](../../web/modules/operations/support/pages/QueuePage.tsx) | Search open work | Share the queue assignee selection | Separate due-soon tickets from overdue work | [QueuePage L103](../../web/modules/operations/support/pages/QueuePage.test.tsx#L103) · [QueuePage L117](../../web/modules/operations/support/pages/QueuePage.test.tsx#L117) · [QueuePage L130](../../web/modules/operations/support/pages/QueuePage.test.tsx#L130) |
| [Ticket · /erp/support/ticket](../../web/modules/operations/support/pages/TicketPage.tsx) | Keep public and internal drafts separate | Search by message and delivery state | Focus the latest matching message | [TicketPage L165](../../web/modules/operations/support/pages/TicketPage.test.tsx#L165) · [TicketPage L305](../../web/modules/operations/support/pages/TicketPage.test.tsx#L305) · [TicketPage L331](../../web/modules/operations/support/pages/TicketPage.test.tsx#L331) |
| [Help desk · /erp/support/help](../../web/modules/operations/support/pages/HelpDeskPage.tsx) | Limit help results by source | Expand the results | Add search details to an existing request draft | [HelpDeskPage L77](../../web/modules/operations/support/pages/HelpDeskPage.test.tsx#L77) |

| Entity list | Enhancement 1 | Enhancement 2 | Enhancement 3 |
|---|---|---|---|
| Tickets (`/erp/support/tickets`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |
| Support cases (`/erp/support/cases`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |
| Ticket comments (`/erp/support/comments`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |
| Help articles (`/erp/support/articles`) | Move between pages with comma and period | Copy the list link including the typed query | Restore a saved view over pending search edits |

| Record | Eligible action | Enhancement 1 | Enhancement 2 | Enhancement 3 |
|---|---|---|---|---|
| Tickets | `escalate` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Tickets | `resolve` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Tickets | `close` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Support cases | `escalate` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Support cases | `resolve` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
| Support cases | `close` | Find the configured action | Preview the action before submission | Copy its record, confirmation and input context |
