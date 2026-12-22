import { useMemo } from 'react';
import { erpModulePath } from '@erp/erpPaths';
import { areBackendCodesEnabled } from '@linearbits/sdk';
import { callErpFunction, listEntities, type EntityPage } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpBootstrap, useErpCan } from '@erp/hooks/useErpSession';
import { countPeriodExpenses } from '../lib/expenseReads';
import { financePath, trialBalancePath } from '../lib/links';
import { closeChecklist, latestSignOffs, type FiscalPeriodRow } from '../lib/periodClose';
import { num, type TrialBalance } from '../lib/statements';
import { useStatement } from './useStatement';

interface PendingSaleJournals {
  readonly items?: readonly unknown[] | null;
  readonly total?: number;
}

interface SubledgerReconciliation {
  readonly balanced?: boolean;
}

interface OpenExpenses {
  readonly pending: number;
  readonly approved: number;
}

/**
 * Everything the close checklist of a fiscal period reads (unposted journals,
 * till sales waiting to post, open expenses, the trial balance, the
 * subledgers, depreciation, signed-off statements), and the checks it makes of them. `readTimes`
 * holds when each read the viewer may run last succeeded, for "Updated …".
 */
export function useCloseChecks(period: FiscalPeriodRow | null | undefined, today: string) {
  const can = useErpCan();
  const enabledModules = useErpBootstrap().data?.enabledModules;
  const assetsOn = areBackendCodesEnabled(['assets'], enabledModules);
  const start = period?.start ?? '';
  const end = period?.end ?? '';

  const canJournals = can('journalentry:view');
  const journals = useErpResource<EntityPage>(
    period && canJournals ? `entity:JournalEntry:unposted:${start}:${end}` : null,
    (signal) =>
      listEntities('JournalEntry', {
        filter: { status: { $in: ['draft', 'pending'] }, journal_date: { $gte: start, $lte: end } },
        sort: 'journal_date',
        size: 10,
        fields: ['journal_number', 'journal_date', 'description', 'total_debit', 'status'],
        signal,
      }),
  );
  const saleJournals = useErpResource<PendingSaleJournals>(
    canJournals ? 'fn:listPendingSaleJournals:' : null,
    (signal) =>
      callErpFunction<PendingSaleJournals>('listPendingSaleJournals', { limit: 50 }, signal),
  );
  const expenses = useErpResource<OpenExpenses>(
    period && can('expense:view') ? `entity:Expense:close:${start}:${end}` : null,
    async (signal) => {
      const [pending, approved] = await Promise.all([
        countPeriodExpenses('pending', start, end, signal),
        countPeriodExpenses('approved', start, end, signal),
      ]);
      return { pending, approved };
    },
  );
  const supplierCredits = useErpResource<EntityPage>(
    can('invoice:view') ? 'entity:Invoice:finance-close-supplier-credits' : null,
    (signal) =>
      listEntities('Invoice', {
        filter: { invoice_type: 'purchase_credit_note', status: 'draft' },
        size: 1,
        fields: ['id'],
        signal,
      }),
  );
  const trial = useStatement<TrialBalance>(
    'getTrialBalance',
    period && canJournals ? { to: end } : null,
  );
  const subledger = useErpResource<SubledgerReconciliation>(
    period && can('report:view') ? `fn:getSubledgerReconciliation:${end}` : null,
    (signal) =>
      callErpFunction<SubledgerReconciliation>(
        'getSubledgerReconciliation',
        { as_of: end },
        signal,
      ),
  );
  const schedules = useErpResource<EntityPage>(
    assetsOn && can('depreciationschedule:view')
      ? 'entity:DepreciationSchedule:finance-close-active'
      : null,
    (signal) =>
      listEntities('DepreciationSchedule', {
        filter: { status: 'active' },
        size: 1,
        fields: ['name'],
        signal,
      }),
  );
  const lastDepreciation = useErpResource<EntityPage>(
    assetsOn && can('depreciationentries:view')
      ? 'entity:DepreciationEntry:finance-close-latest'
      : null,
    (signal) =>
      listEntities('DepreciationEntry', {
        sort: '-entry_date',
        size: 1,
        fields: ['entry_date'],
        signal,
      }),
  );
  const signOffs = useErpResource<EntityPage>(
    canJournals ? 'entity:BankSignOff:finance-close' : null,
    (signal) =>
      listEntities('BankSignOff', {
        filter: { status: 'completed' },
        sort: '-statement_date',
        size: 200,
        fields: ['account_id', 'statement_date'],
        signal,
      }),
  );

  const checks = useMemo(() => {
    if (!period) return [];
    return closeChecklist({
      period,
      today,
      unpostedJournals: journals.data ? journals.data.total : undefined,
      pendingSaleJournals: saleJournals.data
        ? (saleJournals.data.total ?? saleJournals.data.items?.length ?? 0)
        : undefined,
      pendingExpenses: expenses.data?.pending,
      unpaidExpenses: expenses.data?.approved,
      draftSupplierCredits: supplierCredits.data?.total,
      trialBalanced: trial.data ? trial.data.is_balanced : undefined,
      trialDifference: trial.data ? num(trial.data.difference) : undefined,
      subledgerBalanced:
        subledger.data && typeof subledger.data.balanced === 'boolean'
          ? subledger.data.balanced
          : undefined,
      activeSchedules: schedules.data ? schedules.data.total : undefined,
      lastDepreciationMonth: lastDepreciation.data
        ? String(lastDepreciation.data.items[0]?.['entry_date'] ?? '').slice(0, 7)
        : undefined,
      signedOffTo: signOffs.data ? latestSignOffs(signOffs.data.items) : undefined,
      links: {
        journals: financePath('journals', { status: 'draft' }),
        saleJournals: financePath('journals'),
        expenses: financePath('expense-board'),
        supplierCredits: financePath('supplier-credits', { status: 'draft' }),
        trialBalance: trialBalancePath('', end),
        subledger: financePath('receivables'),
        depreciation: erpModulePath('assets'),
        bank: financePath('bank-reconciliation', { from: start, to: end }),
      },
    });
  }, [
    period,
    today,
    journals.data,
    saleJournals.data,
    expenses.data,
    supplierCredits.data,
    trial.data,
    subledger.data,
    schedules.data,
    lastDepreciation.data,
    signOffs.data,
    start,
    end,
  ]);

  const reload = () => {
    journals.reload();
    saleJournals.reload();
    expenses.reload();
    supplierCredits.reload();
    trial.reload();
    subledger.reload();
    schedules.reload();
    lastDepreciation.reload();
    signOffs.reload();
  };

  return {
    checks,
    journals,
    loading: journals.loading || trial.loading,
    readTimes: [
      ...(canJournals ? [saleJournals.updatedAt, signOffs.updatedAt] : []),
      ...(period && canJournals ? [journals.updatedAt, trial.updatedAt] : []),
      ...(period && can('expense:view') ? [expenses.updatedAt] : []),
      ...(period && can('report:view') ? [subledger.updatedAt] : []),
      ...(can('depreciationschedule:view')
        ? [schedules.updatedAt, lastDepreciation.updatedAt]
        : []),
    ],
    reload,
  } as const;
}
