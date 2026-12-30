import { useEffect, useState } from 'react';
import { useToast } from '@linearbits/sdk/ui';
import { createEntity, updateEntity } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import {
  cellWrite,
  savedMonthsNotice,
  spreadEvenly,
  type GridRow,
  type MonthColumn,
} from './budgetGrid';

interface CellChange {
  readonly month: MonthColumn;
  readonly amount: number;
}

interface Failure {
  readonly budgetId: string;
  readonly message: string;
}

/** The `isSaving` month key of a row's yearly total while it spreads. */
export const YEAR_KEY = 'year';

/**
 * Saves amounts typed into the planner grid: each month creates or updates
 * its draft line, a yearly total spreads evenly over the months. Tracks the
 * cells being saved and the last error, both for the budget they belong to.
 * A saved cell counts as saving until the budget lines have been read again
 * (`reload` restarts any read already under way, so the read that clears it
 * includes the write); it cannot be written twice before the grid shows its line,
 * so it stays busy while that read has failed, until one succeeds.
 */
export function usePlanWriter({
  budgetId,
  year,
  months,
  accountLabel,
  money,
  reloading,
  readFailed,
  reload,
  decimals = 2,
}: {
  readonly budgetId: string;
  readonly year: number;
  readonly months: readonly MonthColumn[];
  readonly accountLabel: (accountId: string) => string;
  readonly money: (value: number) => string;
  /** The budget lines are being read. */
  readonly reloading: boolean;
  /** The last read of the budget lines failed: the grid may not show a saved line yet. */
  readonly readFailed: boolean;
  /** Reads the budget lines again, restarting a read already under way. */
  readonly reload: () => void;
  /** The budget currency's decimals: a yearly total spreads to them. */
  readonly decimals?: number | undefined;
}) {
  const toast = useToast();
  const [saving, setSaving] = useState<ReadonlySet<string>>(() => new Set());
  const [settling, setSettling] = useState<ReadonlySet<string>>(() => new Set());
  const [failure, setFailure] = useState<Failure | null>(null);
  useEffect(() => {
    if (!reloading && !readFailed)
      setSettling((current) => (current.size === 0 ? current : new Set()));
  }, [reloading, readFailed]);
  const cellKey = (accountId: string, monthKey: string) => `${budgetId}:${accountId}:${monthKey}`;

  const writeCells = async (row: GridRow, changes: readonly CellChange[], spread = false) => {
    const keys = changes.map((c) => cellKey(row.accountId, c.month.key));
    const rowKeys = spread ? [cellKey(row.accountId, YEAR_KEY)] : [];
    const writes = changes.map((change) =>
      cellWrite(
        row.cells[change.month.key],
        change.amount,
        {
          budgetId,
          accountId: row.accountId,
          accountLabel: accountLabel(row.accountId),
          month: change.month,
          year,
        },
        decimals,
      ),
    );
    const planned = writes.filter((w) => w.kind !== 'none').length;
    setSaving((current) => new Set([...current, ...keys, ...rowKeys]));
    setFailure(null);
    const done: string[] = [];
    let failed = false;
    try {
      for (const [i, write] of writes.entries()) {
        if (write.kind === 'create') await createEntity('BudgetLine', { ...write.payload });
        else if (write.kind === 'update') {
          await updateEntity(
            'BudgetLine',
            write.id,
            { amount: write.amount },
            write.updatedAt || undefined,
          );
        } else continue;
        done.push(keys[i] ?? '');
      }
    } catch (err) {
      failed = true;
      setFailure({
        budgetId,
        message:
          err instanceof Error && err.message ? err.message : 'The budget line was not saved.',
      });
    } finally {
      const written = done.length;
      if (written > 0) {
        setSettling((current) => new Set([...current, ...done, ...rowKeys]));
        invalidateErpResources('entity:BudgetLine:');
        invalidateErpResources('entity:Budget:');
        invalidateErpResources('fn:getBudgetVsActual:');
        reload();
        if (changes.length > 1) {
          const notice = savedMonthsNotice(written, planned, failed);
          toast.push(notice.message, notice.tone);
        }
      }
      setSaving((current) => {
        const next = new Set(current);
        for (const key of [...keys, ...rowKeys]) next.delete(key);
        return next;
      });
    }
  };

  const writeCell = (row: GridRow, month: MonthColumn, amount: number) =>
    void writeCells(row, [{ month, amount }]);

  const spreadRow = (row: GridRow, yearly: number) => {
    const monthly = yearly - row.other;
    if (monthly < 0) {
      setFailure({
        budgetId,
        message: `${accountLabel(row.accountId)} already has ${money(row.other)} in other periods.`,
      });
      return;
    }
    const parts = spreadEvenly(monthly, months.length, decimals);
    void writeCells(
      row,
      months.map((month, i) => ({ month, amount: parts[i] ?? 0 })),
      true,
    );
  };

  const fillBlanks = (row: GridRow, blanks: readonly MonthColumn[], amount: number) =>
    void writeCells(
      row,
      blanks.map((month) => ({ month, amount })),
      true,
    );

  const isSaving = (accountId: string, monthKey: string) => {
    const key = cellKey(accountId, monthKey);
    return saving.has(key) || settling.has(key);
  };
  const error = failure && failure.budgetId === budgetId ? failure.message : null;

  return { error, isSaving, writeCell, spreadRow, fillBlanks } as const;
}
