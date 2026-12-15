import { Link } from 'react-router-dom';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { countOf } from '@erp/kit/format';
import type { PivotChart } from '../lib/pivotChart';

/**
 * The pivot as horizontal bars: one per row group, stacked by column when the
 * pivot has one. Each bar opens the group's records when the list can filter
 * to it. The figures are in the bar labels, so the bars are decoration. The
 * section around it shows the title, so the caption is for screen readers.
 */
export function PivotBars({
  chart,
  title,
  rowLabel,
  colLabel,
  format,
  linkFor,
}: {
  readonly chart: PivotChart;
  readonly title: string;
  readonly rowLabel: string;
  readonly colLabel: string | null;
  readonly format: (value: number) => string;
  readonly linkFor: (row: number) => string | null;
}) {
  return (
    <figure className="m-0 flex min-w-0 flex-col gap-2">
      <figcaption className="sr-only">
        {`${title}, by ${rowLabel.toLowerCase()}${chart.stacked && colLabel ? `, stacked by ${colLabel.toLowerCase()}` : ''}`}
      </figcaption>
      {chart.legend.length > 0 && (
        <ul
          aria-label={colLabel ?? 'Series'}
          className={cn(chromeText.xs, 'flex flex-wrap gap-x-3 gap-y-1 text-ink3')}
        >
          {chart.legend.map((entry) => (
            <li key={entry.key} className="inline-flex items-center gap-1.5">
              <span
                aria-hidden="true"
                data-erp-hue={entry.hue}
                className="size-2.5 rounded-[3px] bg-[var(--eh)]"
              />
              {entry.label}
            </li>
          ))}
        </ul>
      )}
      <ol className="flex flex-col gap-1" aria-label={title}>
        {chart.bars.map((bar) => {
          const to = linkFor(bar.row);
          const breakdown = chart.stacked
            ? bar.parts.map((p) => `${p.label} ${format(p.value)}`).join(', ')
            : '';
          const body = (
            <>
              <span
                className={cn(chromeText.sm, 'w-[min(14rem,38%)] shrink-0 truncate text-ink')}
                title={bar.label}
              >
                {bar.label}
              </span>
              <span className="relative flex h-5 min-w-0 flex-1 items-center">
                <span
                  aria-hidden="true"
                  className="flex h-3.5 overflow-hidden rounded-[3px]"
                  style={{ width: `${Math.max(bar.length > 0 ? 1.5 : 0, bar.length * 100)}%` }}
                >
                  {bar.parts.map((part) => (
                    <span
                      key={part.key}
                      data-erp-hue={part.hue}
                      className={cn(
                        'h-full',
                        chart.stacked
                          ? 'bg-[var(--eh)]'
                          : 'bg-[linear-gradient(90deg,var(--eh),var(--eh-2))]',
                        part.value < 0 && 'opacity-50',
                      )}
                      style={{ width: `${part.share * 100}%` }}
                    />
                  ))}
                </span>
              </span>
              <span className={cn(chromeText.sm, 'erp-num w-28 shrink-0 font-medium text-ink')}>
                {format(bar.value)}
              </span>
              {breakdown && <span className="sr-only">{`: ${breakdown}`}</span>}
            </>
          );
          return (
            <li key={bar.key}>
              {to ? (
                <Link
                  to={to}
                  className={cn(
                    focusRing,
                    'flex min-h-8 min-w-0 items-center gap-2 rounded-[calc(var(--radius)-2px)] px-1 py-0.5 hover:bg-[var(--eh-soft)] sm:min-h-0',
                  )}
                >
                  {body}
                </Link>
              ) : (
                <div className="flex min-w-0 items-center gap-2 px-1 py-0.5">{body}</div>
              )}
            </li>
          );
        })}
      </ol>
      {(chart.hiddenBars > 0 || chart.hasNegative) && (
        <p className={cn(chromeText.xs, 'text-ink3')}>
          {chart.hiddenBars > 0 &&
            `${countOf(chart.hiddenBars, `smaller ${rowLabel.toLowerCase()} group`)} ${chart.hiddenBars === 1 ? 'is' : 'are'} in the table. `}
          {chart.hasNegative && 'Bars show size; faded parts are below zero.'}
        </p>
      )}
    </figure>
  );
}
