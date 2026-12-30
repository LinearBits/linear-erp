import { useState } from 'react';
import { useToast } from '@linearbits/sdk/ui';
import { countOf, formatCount } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import type { BankReconciliation, BankRuleMatch, BankStatementLine } from '../lib/bankStatement';
import { TRANSFER_INVALIDATES } from './TransferForm';
import { useBankStatementPreview } from './useBankStatementPreview';

/** What matching can change: the reconciliation, and the ledger when a fee is posted or reversed. */
const MATCH_INVALIDATES = [...TRANSFER_INVALIDATES, 'fn:getUnsettledCardSales:'] as const;

const refresh = () => MATCH_INVALIDATES.forEach((prefix) => invalidateErpResources(prefix));

/**
 * Matching statement lines to ledger lines (`matchBankStatementLine`,
 * `unmatchBankStatementLine`), posting lines by rule
 * (`matchBankStatementLines`), removing lines imported by mistake
 * (`removeBankStatementLines`), and reading then importing a bank statement
 * file (`importBankStatement`). Each line is busy on its own while it saves;
 * `accepting` holds while every suggestion is being accepted.
 */
export function useReconciliationActions({
  accountId,
  decimals,
  range,
  onWiden,
}: {
  readonly accountId: string;
  readonly decimals: number;
  readonly range: { readonly from: string; readonly to: string } | null;
  /** Widens the period so an imported statement's dates are all on screen. */
  readonly onWiden: (from: string, to: string) => void;
}) {
  const toast = useToast();
  const statement = useBankStatementPreview(accountId, decimals);
  const { preview, parseError, onFile } = statement;
  const [importing, setImporting] = useState(false);
  const [busy, setBusy] = useState<ReadonlySet<string>>(new Set());
  const [accepting, setAccepting] = useState(false);

  const withBusy = async (id: string, action: () => Promise<unknown>) => {
    setBusy((current) => new Set(current).add(id));
    try {
      await action();
      return true;
    } catch (err) {
      toast.push(err instanceof Error && err.message ? err.message : 'That did not work.', 'error');
      return false;
    } finally {
      setBusy((current) => {
        const next = new Set(current);
        next.delete(id);
        return next;
      });
    }
  };

  const match = async (line: BankStatementLine, ledgerId: string) => {
    const ok = await withBusy(line.id, () =>
      callErpFunction('matchBankStatementLine', {
        statement_line_id: line.id,
        ledger_id: ledgerId,
      }),
    );
    if (ok) {
      toast.push('Statement line matched', 'success');
      refresh();
    }
  };

  const unmatch = async (line: BankStatementLine) => {
    const ok = await withBusy(line.id, () =>
      callErpFunction('unmatchBankStatementLine', { statement_line_id: line.id }),
    );
    if (ok) {
      toast.push('Match removed', 'success');
      refresh();
    }
  };

  const remove = async (ids: readonly string[]) => {
    try {
      await callErpFunction('removeBankStatementLines', { statement_line_ids: ids });
      toast.push(`${countOf(ids.length, 'statement line')} removed`, 'success');
      refresh();
      return true;
    } catch (err) {
      toast.push(err instanceof Error && err.message ? err.message : 'That did not work.', 'error');
      return false;
    }
  };

  const eachLine = async <T extends { readonly statement_line_id: string }>(
    items: readonly T[],
    save: (item: T) => Promise<unknown>,
    done: string,
  ) => {
    let saved = 0;
    for (const item of items) {
      if (await withBusy(item.statement_line_id, () => save(item))) saved += 1;
    }
    if (saved > 0) toast.push(`${countOf(saved, 'line')} ${done}`, 'success');
    refresh();
  };

  const acceptSuggestions = async (suggestions: NonNullable<BankReconciliation['suggestions']>) => {
    setAccepting(true);
    await eachLine(
      suggestions,
      (s) =>
        callErpFunction('matchBankStatementLine', {
          statement_line_id: s.statement_line_id,
          ledger_id: s.ledger_id,
        }),
      'matched',
    );
    setAccepting(false);
  };

  const postByRule = (matches: readonly BankRuleMatch[]) =>
    eachLine(
      matches,
      (m) =>
        callErpFunction('matchBankStatementLines', {
          statement_line_id: m.statement_line_id,
          difference_account_id: m.account_id,
          ...(m.note ? { difference_note: m.note } : {}),
        }),
      'posted',
    );

  const importPreview = async () => {
    if (!preview || !accountId) return;
    setImporting(true);
    try {
      const result = await callErpFunction<{
        imported?: number;
        skipped?: number;
        signed_off?: number;
      }>('importBankStatement', { account_id: accountId, lines: preview.lines });
      const imported = Number(result.imported) || 0;
      const skipped = Number(result.skipped) || 0;
      const signedOff = Number(result.signed_off) || 0;
      toast.push(
        [
          `${countOf(imported, 'line')} imported`,
          skipped ? `${formatCount(skipped)} already there` : '',
          signedOff ? `${formatCount(signedOff)} left out of a signed-off period` : '',
        ]
          .filter(Boolean)
          .join(', '),
        'success',
      );
      const days = preview.lines.map((l) => l.date).sort();
      const first = days[0];
      const last = days[days.length - 1];
      refresh();
      if (!statement.isCurrentScope()) return;
      statement.cancelPreview(preview);
      if (first && last && range && (first < range.from || last > range.to)) {
        onWiden(first < range.from ? first : range.from, last > range.to ? last : range.to);
      }
    } catch (err) {
      toast.push(
        err instanceof Error && err.message ? err.message : 'Could not import the statement.',
        'error',
      );
    } finally {
      setImporting(false);
    }
  };

  return {
    busy,
    accepting,
    preview,
    parseError,
    importing,
    match,
    unmatch,
    remove,
    refresh,
    acceptSuggestions,
    postByRule,
    onFile,
    importPreview,
    cancelPreview: () => statement.cancelPreview(),
    swapPreview: statement.swapPreview,
  } as const;
}
