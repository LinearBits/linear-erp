import { AlarmClockIcon, CheckCircle2Icon, ClockIcon, ListTodoIcon } from 'lucide-react';
import { Meter } from '@linearbits/sdk/ui';
import { countOf, formatCount, formatPercent } from '@erp/kit/format';
import { KpiStripSkeleton } from '@erp/components/CommerceBlocks';
import { KpiRow } from '@erp/components/HubParts';
import { StatTile } from '@erp/components/charts/StatParts';
import type { ProjectProgress, ProjectTimeline } from '../lib/projectDetail';

const UNKNOWN = '—';
const NOT_LOADED = 'Tasks could not load';

/**
 * A project's headline tiles: work done, open tasks, overdue, and where the
 * calendar stands (warned when the days run well ahead of the work). When the
 * tasks could not load, their tiles say so instead of showing zeros.
 */
export function ProjectFigures({
  progress,
  timeline,
  loading,
  busy,
  failed,
  boardPath,
}: {
  readonly progress: ProjectProgress;
  readonly timeline: ProjectTimeline | null;
  readonly loading: boolean;
  readonly busy: boolean;
  readonly failed: boolean;
  readonly boardPath: string;
}) {
  const elapsed = timeline?.elapsedPercent ?? null;
  const percent = failed ? null : progress.percent;
  if (loading) return <KpiStripSkeleton count={4} />;
  return (
    <KpiRow label="Project figures" busy={busy}>
      <StatTile
        label="Work done"
        icon={CheckCircle2Icon}
        value={percent === null ? UNKNOWN : formatPercent(percent, 0)}
        hint={
          failed
            ? NOT_LOADED
            : progress.total === 0
              ? 'No tasks yet'
              : `${formatCount(progress.done)} of ${countOf(progress.total, 'task')}`
        }
        tone={percent === 100 ? 'good' : 'neutral'}
        footer={
          percent !== null && (
            <Meter
              value={percent}
              max={100}
              tone="good"
              height={4}
              label={`${formatPercent(percent, 0)} of tasks done`}
            />
          )
        }
      />
      <StatTile
        label="Open tasks"
        icon={ListTodoIcon}
        value={failed ? UNKNOWN : formatCount(progress.open)}
        hint={
          failed
            ? NOT_LOADED
            : `${formatCount(progress.byStatus['in_progress'] ?? 0)} in progress · ${formatCount(progress.byStatus['review'] ?? 0)} in review`
        }
        to={boardPath}
      />
      <StatTile
        label="Overdue"
        icon={AlarmClockIcon}
        value={failed ? UNKNOWN : formatCount(progress.overdue)}
        hint={failed ? NOT_LOADED : 'Open past their due date'}
        tone={!failed && progress.overdue > 0 ? 'bad' : 'neutral'}
      />
      <StatTile
        label="Calendar"
        icon={ClockIcon}
        value={timeline?.label ?? UNKNOWN}
        hint={
          elapsed !== null
            ? `${formatPercent(elapsed, 0)} of the planned days gone`
            : 'Set start and end dates to track it'
        }
        tone={timeline?.tone ?? 'neutral'}
        footer={
          elapsed !== null && (
            <Meter
              value={elapsed}
              max={100}
              tone={percent !== null && elapsed > percent + 20 ? 'warn' : 'accent'}
              height={4}
              label={`${formatPercent(elapsed, 0)} of the planned days gone`}
            />
          )
        }
      />
    </KpiRow>
  );
}
