/** The cached reads a posting changes: journals, ledger lines, and the statements built on them. */
export const LEDGER_CACHES = [
  'entity:JournalEntry:',
  'entity:TransactionLedger:',
  'fn:getJournalSchedules:',
  'fn:getTrialBalance:',
  'fn:getProfitLoss:',
  'fn:getBalanceSheet:',
  'fn:getCashFlow:',
  'fn:getFinanceMetrics:',
] as const;
