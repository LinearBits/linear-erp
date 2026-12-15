import { Link } from 'react-router-dom';
import { chromeText, cn, focusRing, Meter } from '@linearbits/sdk/ui';
import { dayMediumLabel } from '@erp/kit/days';
import type { ErpFieldOption, ErpRecord } from '@erp/kit/entity';
import { countOf, formatCount } from '@erp/kit/format';
import { StatusChip } from '@erp/components/CommerceBlocks';
import { journalPath } from '../lib/links';
import type { CloseSummary, FiscalPeriodRow } from '../lib/periodClose';

/** The fiscal periods, newest first, the open one marked; picking one opens its close. */
export function PeriodList({
  periods,
  activeId,
  statusOptions,
  onPick,
}: {
  readonly periods: readonly FiscalPeriodRow[];
  readonly activeId: string | undefined;
  readonly statusOptions: readonly ErpFieldOption[];
  readonly onPick: (id: string) => void;
}) {
  return (
    <ul className="m-0 flex max-h-[32rem] list-none flex-col gap-0.5 overflow-y-auto p-1.5">
      {periods.map((p) => {
        const option = statusOptions.find((o) => o.value === p.status);
        const active = p.id === activeId;
        return (
          <li key={p.id}>
            <button
              type="button"
              aria-current={active ? 'true' : undefined}
              onClick={() => onPick(p.id)}
              className={cn(
                focusRing,
                chromeText.sm,
                'flex min-h-8 w-full items-center gap-2 rounded-[var(--radius)] px-2 py-1.5 text-start',
                active ? 'bg-[var(--eh-soft)] font-semibold text-ink' : 'text-ink2 hover:bg-panel2',
              )}
            >
              <span className="min-w-0 flex-1 truncate">{p.name}</span>
              {option && <StatusChip option={option} />}
            </button>
          </li>
        );
      })}
    </ul>
  );
}

/** How many close checks are done, and how many need fixing or a look. */
export function CloseProgress({ summary }: { readonly summary: CloseSummary }) {
  return (
    <div className="flex flex-col gap-1">
      <div
        className={cn(
          chromeText.xs,
          'flex flex-wrap items-center justify-between gap-x-2 text-ink3',
        )}
      >
        <span>
          {formatCount(summary.done)} of {countOf(summary.total, 'check')} done
        </span>
        <span>
          {summary.blockers > 0 && `${formatCount(summary.blockers)} to fix`}
          {summary.blockers > 0 && summary.warnings > 0 && ' · '}
          {summary.warnings > 0 && `${formatCount(summary.warnings)} to review`}
        </span>
      </div>
      <Meter
        value={summary.done}
        max={Math.max(1, summary.total)}
        tone={summary.blockers > 0 ? 'bad' : summary.warnings > 0 ? 'warn' : 'good'}
        label="Close checklist progress"
      />
    </div>
  );
}

/** The period's draft and pending journals, each opening in the journal editor. */
export function UnpostedJournals({ journals }: { readonly journals: readonly ErpRecord[] }) {
  return (
    <ul className="m-0 flex list-none flex-col p-0">
      {journals.map((j) => (
        <li key={String(j.id)} className="border-b border-edge last:border-0">
          <Link
            to={journalPath(String(j.id))}
            className={cn(
              focusRing,
              chromeText.sm,
              'flex flex-wrap items-center gap-x-3 gap-y-0.5 px-3 py-1.5 hover:bg-panel2',
            )}
          >
            <span className="w-24 shrink-0 font-mono text-ink3">
              {String(j['journal_number'] ?? '') || 'Draft'}
            </span>
            <span className="w-28 shrink-0 text-ink3">
              {dayMediumLabel(String(j['journal_date'] ?? '').slice(0, 10))}
            </span>
            <span className="min-w-0 flex-1 truncate text-ink">
              {String(j['description'] ?? '') || '—'}
            </span>
            <span className={cn(chromeText.xs, 'text-ink3')}>
              {j['status'] === 'pending' ? 'Waiting for approval' : 'Draft'}
            </span>
          </Link>
        </li>
      ))}
    </ul>
  );
}
