import { ClockIcon } from 'lucide-react';
import { chromeText, cn } from '@linearbits/sdk/ui';
import { dayAxisLabel } from '@erp/kit/days';
import { countOf, formatCount, hourLabel } from '@erp/kit/format';
import { ErpSection } from '@erp/components/PageKit';
import type { HourCover } from '../lib/rota';

const HOURS = Array.from({ length: 24 }, (_, hour) => hour);
const weekday = (day: string) => dayAxisLabel(day, 7);

/** Fill for a staffed cell: the more people on shift, the stronger the hue. */
function fill(count: number, max: number): string {
  const share = Math.round(14 + (count / max) * 46);
  return `color-mix(in oklab, var(--eh, var(--accent)) ${share}%, transparent)`;
}

/**
 * The week's cover hour by hour: one row per day, one cell per hour, shaded
 * by how many people are on shift. The table reads cell by cell for screen
 * readers; the busiest hour is named above it.
 */
export function CoverageHeatmap({
  cover,
  peak,
}: {
  readonly cover: readonly HourCover[];
  readonly peak: { readonly day: string; readonly hour: number; readonly people: number } | null;
}) {
  const max = Math.max(1, ...cover.flatMap((c) => c.hours));
  const empty = cover.reduce(
    (sum, c) => sum + c.hours.filter((n, hour) => n === 0 && hour >= 8 && hour < 20).length,
    0,
  );
  return (
    <ErpSection
      title="Cover by hour"
      icon={ClockIcon}
      landmark
      padded
      keepDescription
      resetKeys={[cover]}
      description={`${
        peak
          ? `Busiest: ${weekday(peak.day)} ${hourLabel(peak.hour)}, ${formatCount(peak.people)} on shift`
          : 'Nobody on shift this week'
      }${empty > 0 ? ` · ${countOf(empty, 'daytime hour')} uncovered` : ''}`}
    >
      <div className="overflow-x-auto">
        <table className="w-full min-w-[46rem] table-fixed border-separate border-spacing-0.5">
          <caption className="sr-only">People on shift during each hour of each day</caption>
          <thead>
            <tr>
              <th scope="col" className="w-12">
                <span className="sr-only">Day</span>
              </th>
              {HOURS.map((hour) => (
                <th
                  key={hour}
                  scope="col"
                  className={cn(chromeText.tight, 'px-0 text-start font-normal text-ink3')}
                >
                  {hour % 3 === 0 ? (
                    hourLabel(hour)
                  ) : (
                    <span className="sr-only">{hourLabel(hour)}</span>
                  )}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {cover.map(({ day, hours }) => (
              <tr key={day}>
                <th
                  scope="row"
                  className={cn(chromeText.xs, 'pe-1 text-start font-medium text-ink2')}
                >
                  {weekday(day)}
                </th>
                {hours.map((count, hour) => (
                  <td
                    key={hour}
                    title={`${weekday(day)} ${hourLabel(hour)}: ${formatCount(count)} on shift`}
                    style={count > 0 ? { background: fill(count, max) } : undefined}
                    className={cn(
                      chromeText.tight,
                      'h-6 rounded-sm border border-edge text-center text-ink tabular-nums',
                    )}
                  >
                    {count > 0 ? formatCount(count) : <span className="sr-only">0</span>}
                  </td>
                ))}
              </tr>
            ))}
          </tbody>
        </table>
        <p className={cn(chromeText.xs, 'mt-1.5 flex items-center gap-1.5 text-ink3')}>
          <span>Fewer</span>
          <span
            aria-hidden="true"
            className="h-2 w-16 rounded-full rtl:-scale-x-100"
            style={{
              background:
                'linear-gradient(to right, color-mix(in oklab, var(--eh, var(--accent)) 14%, transparent), color-mix(in oklab, var(--eh, var(--accent)) 60%, transparent))',
            }}
          />
          <span>More people on shift. Cancelled shifts are left out.</span>
        </p>
      </div>
    </ErpSection>
  );
}
