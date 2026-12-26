import { chromeText, cn } from '@linearbits/sdk/ui';
import { formatDuration } from '../lib/runTimeline';
import type { RunTone } from '../lib/runs';
import type { Waterfall } from '../lib/waterfall';

const BAR_TONE: Readonly<Record<RunTone, string>> = {
  default: 'bg-ink3/50',
  accent: 'bg-accent',
  good: 'bg-good',
  warn: 'bg-warn',
  bad: 'bg-bad',
};

/** Each step on one time axis: where in the run it started and how long it took. */
export function RunWaterfall({ waterfall }: { readonly waterfall: Waterfall }) {
  const total = formatDuration(waterfall.totalMs) || '0 s';
  return (
    <figure className="m-0 flex flex-col gap-1.5">
      <figcaption className={cn(chromeText.xs, 'flex justify-between text-ink3')}>
        <span>Start</span>
        <span>{`${total} in all`}</span>
      </figcaption>
      <ol aria-label="When each step ran" className="flex flex-col gap-1">
        {waterfall.bars.map((bar) => {
          const took = formatDuration(bar.durationMs) || 'instant';
          return (
            <li
              key={bar.key}
              className="grid grid-cols-[minmax(6rem,30%)_1fr_4.5rem] items-center gap-2"
            >
              <span className={cn(chromeText.xs, 'truncate text-ink2')} title={bar.title}>
                {bar.title}
              </span>
              <span aria-hidden="true" className="relative h-3 rounded-sm bg-panel2">
                <span
                  className={cn(
                    'absolute inset-y-0 rounded-sm',
                    BAR_TONE[bar.tone],
                    bar.live && 'animate-pulse motion-reduce:animate-none',
                    bar.key === waterfall.slowest && 'ring-2 ring-warn/60',
                  )}
                  style={{ insetInlineStart: `${bar.offset * 100}%`, width: `${bar.width * 100}%` }}
                />
              </span>
              <span
                className={cn(
                  chromeText.xs,
                  'text-end tabular-nums',
                  bar.key === waterfall.slowest ? 'font-semibold text-warn' : 'text-ink3',
                )}
              >
                {bar.live ? `${took}…` : took}
                {bar.key === waterfall.slowest && <span className="sr-only"> (slowest step)</span>}
              </span>
            </li>
          );
        })}
      </ol>
    </figure>
  );
}
