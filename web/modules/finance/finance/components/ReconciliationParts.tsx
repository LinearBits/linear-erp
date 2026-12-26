import { useMemo } from 'react';
import { BookOpenTextIcon, ListChecksIcon, ScaleIcon, WalletIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn, Meter } from '@linearbits/sdk/ui';
import { dayMediumLabel } from '@erp/kit/days';
import { countOf, formatCount, formatPercent } from '@erp/kit/format';
import { KpiRow } from '@erp/components/HubParts';
import { ErpSection, ErpToolbar } from '@erp/components/PageKit';
import { StatTile } from '@erp/components/charts/StatParts';
import type {
  BankReconciliation,
  ReconciliationProgress as Progress,
  ReconciliationSummary,
  StatementLineInput,
} from '../lib/bankStatement';

/** A parsed bank statement waiting to be imported. */
export interface StatementPreview {
  readonly fileName: string;
  readonly lines: readonly StatementLineInput[];
  readonly skipped: number;
}

/** What a parsed statement holds (its dates, money in and out) before it is imported; screen only. */
export function StatementImportPreview({
  preview,
  accountName,
  importing,
  money,
  onSwap,
  onCancel,
  onImport,
}: {
  readonly preview: StatementPreview;
  readonly accountName: string;
  readonly importing: boolean;
  readonly money: (value: number) => string;
  /** Turns money in into money out and back, for files that list charges as positive. */
  readonly onSwap: () => void;
  readonly onCancel: () => void;
  readonly onImport: () => void;
}) {
  const facts = useMemo(() => {
    const days = preview.lines.map((l) => l.date).sort();
    let moneyIn = 0;
    let moneyOut = 0;
    for (const line of preview.lines) {
      if (line.amount > 0) moneyIn += line.amount;
      else moneyOut -= line.amount;
    }
    return { first: days[0] ?? '', last: days[days.length - 1] ?? '', moneyIn, moneyOut };
  }, [preview.lines]);

  return (
    <ErpSection
      id="statement-import"
      title={`Import ${preview.fileName}`}
      collapsible={false}
      padded
      data-print="hide"
    >
      <ErpToolbar
        label="Statement import"
        start={
          <p className={cn(chromeText.sm, 'm-0 min-w-0 flex-1 text-ink2')}>
            {countOf(preview.lines.length, 'line')} from {dayMediumLabel(facts.first)} to{' '}
            {dayMediumLabel(facts.last)}: money in {money(facts.moneyIn)}, money out{' '}
            {money(facts.moneyOut)}.
            {preview.skipped > 0 &&
              ` ${countOf(preview.skipped, 'row')} without an amount are left out.`}{' '}
            Lines imported before are skipped.
          </p>
        }
        end={
          <>
            <Btn variant="ghost" onClick={onCancel} disabled={importing}>
              Cancel
            </Btn>
            <Btn variant="quiet" onClick={onSwap} disabled={importing}>
              Swap money in and out
            </Btn>
            <Btn variant="primary" onClick={onImport} loading={importing}>
              {importing ? 'Importing…' : `Import to ${accountName || 'the account'}`}
            </Btn>
          </>
        }
      />
    </ErpSection>
  );
}

/** How many statement lines are matched, and the difference still to explain. */
export function ReconciliationProgressBar({
  matched,
  statementLines,
  progress,
  unmatchedStatement,
  unmatchedLedger,
  money,
}: {
  readonly matched: number;
  readonly statementLines: number;
  readonly progress: Progress;
  readonly unmatchedStatement: number;
  readonly unmatchedLedger: number;
  readonly money: (value: number) => string;
}) {
  return (
    <div className="flex flex-col gap-1.5 rounded-[var(--radius)] border border-edge bg-panel px-[var(--erp-panel-pad,0.75rem)] py-2">
      <div
        className={cn(
          chromeText.xs,
          'flex flex-wrap items-baseline justify-between gap-2 text-ink3',
        )}
      >
        <span>
          {formatCount(matched)} of {countOf(statementLines, 'statement line')} matched (
          {formatPercent(progress.matchedShare * 100, 0)})
        </span>
        {progress.reconciled ? (
          <Chip tone="good">Reconciled</Chip>
        ) : (
          <span
            className={cn(
              chromeText.sm,
              'erp-num',
              progress.difference === 0 ? 'text-ink2' : 'font-semibold text-warn',
            )}
          >
            Difference to explain: {money(progress.difference)}
          </span>
        )}
      </div>
      <Meter
        value={progress.matchedShare}
        max={1}
        tone={progress.reconciled ? 'good' : progress.matchedShare >= 0.9 ? 'accent' : 'warn'}
        height={6}
        label="Statement lines matched"
      />
      {!progress.reconciled && (
        <p className={cn(chromeText.tight, 'm-0 text-ink3')}>
          Unmatched on the statement {money(unmatchedStatement)} less unmatched in the books{' '}
          {money(unmatchedLedger)}. Accept the suggestions, then match or post what is left (bank
          fees, interest).
        </p>
      )}
    </div>
  );
}

/** The book balance, the statement total, what is unmatched on each side, and what is matched. */
export function ReconciliationKpis({
  data,
  summary,
  busy,
  money,
}: {
  readonly data: BankReconciliation;
  readonly summary: ReconciliationSummary;
  readonly busy: boolean;
  readonly money: (value: number) => string;
}) {
  return (
    <KpiRow label="Reconciliation summary" busy={busy}>
      <StatTile
        icon={BookOpenTextIcon}
        label="Book balance"
        value={money(Number(data.book_balance) || 0)}
        hint={`Ledger on ${dayMediumLabel(data.to)}`}
      />
      <StatTile
        icon={WalletIcon}
        label="Statement total"
        value={money(Number(data.statement_total) || 0)}
        hint={`${countOf(summary.statementLines, 'line')} in the period`}
      />
      <StatTile
        icon={ScaleIcon}
        label="Unmatched on statement"
        value={money(Number(data.unmatched_statement) || 0)}
        hint={countOf(summary.unmatchedStatementLines, 'line')}
        tone={summary.unmatchedStatementLines > 0 ? 'warn' : 'good'}
      />
      <StatTile
        icon={BookOpenTextIcon}
        label="Unmatched in the books"
        value={money(Number(data.unmatched_ledger) || 0)}
        hint={countOf(summary.unmatchedLedgerLines, 'ledger line')}
        tone={summary.unmatchedLedgerLines > 0 ? 'warn' : 'good'}
      />
      <StatTile
        icon={ListChecksIcon}
        label="Matched"
        value={formatCount(summary.matched)}
        hint={money(summary.matchedAmount)}
        tone={
          summary.statementLines > 0 && summary.matched === summary.statementLines
            ? 'good'
            : 'neutral'
        }
      />
    </KpiRow>
  );
}
