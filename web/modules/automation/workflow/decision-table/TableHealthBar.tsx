import { CheckCircle2Icon, PlusIcon, SortAscIcon, TriangleAlertIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn } from '@linearbits/sdk/ui';
import { countOf } from '@erp/kit/format';
import type { TableInsights } from './tableInsights';

/** Sleek single-line health strip for a decision table with one-click fixes. */
export function TableHealthBar({
  insights,
  rowCount,
  matchedIndex,
  onJumpMatched,
  onAddCatchAll,
  onTightenOrder,
}: {
  readonly insights: TableInsights;
  readonly rowCount: number;
  readonly matchedIndex: number | null;
  readonly onJumpMatched: () => void;
  readonly onAddCatchAll: () => void;
  readonly onTightenOrder: () => void;
}) {
  if (rowCount === 0 && matchedIndex === null) return null;
  const healthy = insights.issueCount === 0;
  return (
    <div className="flex flex-wrap items-center justify-between gap-2 rounded-[var(--radius)] border border-edge bg-panel2/50 px-2.5 py-1.5">
      <div className="flex flex-wrap items-center gap-1.5">
        {healthy ? (
          <Chip tone="good" icon={<CheckCircle2Icon className="size-3" aria-hidden="true" />}>
            Healthy
          </Chip>
        ) : (
          <Chip tone="warn" icon={<TriangleAlertIcon className="size-3" aria-hidden="true" />}>
            {countOf(insights.issueCount, 'hint')}
          </Chip>
        )}
        {insights.duplicateRowIds.size > 0 && (
          <span className={cn(chromeText.xs, 'text-warn')}>
            {countOf(insights.duplicateRowIds.size, 'duplicate row')}
          </span>
        )}
        {insights.shadowedRowIds.size > 0 && (
          <span className={cn(chromeText.xs, 'text-bad')}>
            {countOf(insights.shadowedRowIds.size, 'unreachable row')}
          </span>
        )}
        {insights.emptyAnswerRowIds.size > 0 && (
          <span className={cn(chromeText.xs, 'text-ink2')}>
            {countOf(insights.emptyAnswerRowIds.size, 'blank answer')}
          </span>
        )}
        {insights.missingCatchAll && (
          <span className={cn(chromeText.xs, 'text-ink2')}>No fallback row</span>
        )}
        {matchedIndex !== null && (
          <Btn size="xs" variant="ghost" onClick={onJumpMatched}>
            Jump to row {matchedIndex + 1}
          </Btn>
        )}
      </div>
      <div className="flex flex-wrap items-center gap-1">
        {insights.specificityOutOfOrder && (
          <Btn
            size="xs"
            variant="ghost"
            icon={<SortAscIcon className="size-3" aria-hidden="true" />}
            onClick={onTightenOrder}
          >
            Tighten order
          </Btn>
        )}
        {insights.missingCatchAll && (
          <Btn
            size="xs"
            variant="ghost"
            icon={<PlusIcon className="size-3" aria-hidden="true" />}
            onClick={onAddCatchAll}
          >
            Add fallback
          </Btn>
        )}
      </div>
    </div>
  );
}
