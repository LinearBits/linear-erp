import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { dayLongLabel, localIsoDay } from '@erp/kit/days';
import { formatCount, formatDecimal } from '@erp/kit/format';
import { ErpStack } from '@erp/components/PageKit';
import type { InterviewSession } from '../lib/data';
import { isLiveSession } from '../lib/interviews';
import type { Application } from '../lib/pipeline';
import { MAX_SCORE, recommendationLabel, summarizeRubric } from '../lib/scorecard';
import { SessionStatusChip } from '../components/InterviewParts';

/** Rooms grouped by the day they were opened; a row opens the room's detail. */
export function InterviewDayList({
  days,
  linked,
  onOpen,
}: {
  readonly days: readonly {
    readonly day: string;
    readonly sessions: readonly InterviewSession[];
  }[];
  readonly linked: ReadonlyMap<string, Application> | undefined;
  readonly onOpen: (id: string) => void;
}) {
  const today = localIsoDay();
  return (
    <ErpStack as="ol" tight aria-label="Interviews by day">
      {days.map((group) => (
        <li key={group.day} className="rounded-[var(--radius)] border border-edge bg-panel">
          <h2
            className={cn(
              chromeText.xs,
              'm-0 flex items-center gap-2 border-b border-edge px-3 py-1.5 font-semibold text-ink',
            )}
          >
            <span className="flex-1">
              {group.day === today ? 'Today' : dayLongLabel(group.day)}
            </span>
            <span className="erp-num font-normal text-ink3">
              {`${formatCount(group.sessions.filter(isLiveSession).length)} live · ${formatCount(group.sessions.length)} in all`}
            </span>
          </h2>
          <ul className="flex flex-col">
            {group.sessions.map((s) => {
              const app = s.jobApplicationId ? linked?.get(s.jobApplicationId) : undefined;
              const score = summarizeRubric(s.rubric).average;
              const recommendation = recommendationLabel(s.recommendation);
              return (
                <li key={s.id}>
                  <button
                    tabIndex={0}
                    type="button"
                    onClick={() => onOpen(s.id)}
                    className={cn(
                      focusRing,
                      'flex w-full min-w-0 items-center gap-[var(--erp-gap,0.5rem)] px-3 py-[var(--erp-cell-y,0.4rem)] text-start hover:bg-panel2',
                    )}
                  >
                    <span className="min-w-0 flex-1">
                      <span className={cn(chromeText.sm, 'block truncate font-medium text-ink')}>
                        {s.title}
                      </span>
                      <span className={cn(chromeText.xs, 'block truncate text-ink3')}>
                        {s.jobApplicationId
                          ? (app?.candidate ?? 'Linked application')
                          : 'No candidate linked'}
                        {recommendation ? ` · ${recommendation}` : ''}
                      </span>
                    </span>
                    {score !== null && (
                      <span
                        className={cn(chromeText.xs, 'erp-num font-semibold text-[var(--eh-ink)]')}
                      >
                        {`${formatDecimal(score, 1)}/${MAX_SCORE}`}
                      </span>
                    )}
                    <SessionStatusChip live={isLiveSession(s)} />
                  </button>
                </li>
              );
            })}
          </ul>
        </li>
      ))}
    </ErpStack>
  );
}
