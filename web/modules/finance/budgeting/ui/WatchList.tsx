import { chromeText, cn, Meter } from '@linearbits/sdk/ui';
import type { BudgetLineView } from '../lib/budgetVsActual';
import { LINE_HEALTH, percent } from '../lib/presentation';

/** Budget lines over or near their limit, each with a meter of what is used. */
export function WatchList({
  lines,
  money,
}: {
  readonly lines: readonly BudgetLineView[];
  readonly money: (value: number) => string;
}) {
  return (
    <ul className="flex flex-col">
      {lines.map((line) => {
        const health = LINE_HEALTH[line.health];
        return (
          <li
            key={line.line_id}
            className="border-b border-edge px-[var(--erp-panel-pad,0.75rem)] py-2 last:border-0"
          >
            <div className="flex items-baseline justify-between gap-2">
              <span className={cn(chromeText.sm, 'min-w-0 truncate font-medium text-ink')}>
                {line.label}
              </span>
              <span
                className={cn(
                  chromeText.xs,
                  'erp-num shrink-0 font-semibold',
                  health.tone === 'bad' ? 'text-bad' : 'text-warn',
                )}
              >
                {percent(line.usedPct)}
              </span>
            </div>
            <Meter
              value={Math.min(line.usedPct, 100)}
              max={100}
              tone={health.tone}
              height={4}
              label={`${line.label}: ${percent(line.usedPct)} used`}
            />
            <p className={cn(chromeText.tight, 'mt-0.5 truncate text-ink3')}>
              {line.account} ·{' '}
              <span className="tabular-nums">{money(line.actual + line.encumbered)}</span> of{' '}
              <span className="tabular-nums">{money(line.budgeted)}</span>
            </p>
          </li>
        );
      })}
    </ul>
  );
}
