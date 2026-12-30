import type { ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { Chip, chromeText, cn, focusRing, RADIUS_CTRL, Skeleton } from '@linearbits/sdk/ui';
import { dayShortLabel } from '@erp/kit/days';
import { formatCount, formatPercent } from '@erp/kit/format';
import { shareOfMax } from '@erp/kit/salesAnalytics';
import { BreakdownList } from '@erp/components/charts/StatParts';
import { ErpStack } from '@erp/components/PageKit';
import { Timestamp } from '@erp/components/Timestamp';
import type { InterviewSession } from '../lib/data';
import { applicationLink, interviewLink, pipelineLink } from '../lib/links';
import {
  stageChipTone,
  stageTitle,
  type Application,
  type FunnelStep,
  type Posting,
} from '../lib/pipeline';
import { LinearJobsBadge } from '../components/LinearJobsBadge';

/** The recruitment hub's panel bodies: the stage funnel and its three short lists. */

const lineClass = cn(
  focusRing,
  RADIUS_CTRL,
  '-mx-1.5 flex min-w-0 items-center gap-[var(--erp-gap,0.5rem)] px-1.5 py-1.5 hover:bg-panel2',
);

function ListSkeleton() {
  return (
    <ErpStack tight aria-hidden="true">
      {[0, 1, 2].map((n) => (
        <Skeleton key={n} className="h-9 w-full" />
      ))}
    </ErpStack>
  );
}

/** A panel's body through its read: the failure, a skeleton, the empty state, or the content. */
export function PanelBody({
  failed,
  ready,
  empty,
  children,
}: {
  /** Shown when the read failed with nothing to show. */
  readonly failed?: ReactNode;
  readonly ready: boolean;
  /** Shown instead of the content when there is nothing to list. */
  readonly empty?: ReactNode;
  readonly children: ReactNode;
}) {
  if (failed) return failed;
  if (!ready) return <ListSkeleton />;
  return empty ?? children;
}

function TwoLines({ title, detail }: { readonly title: ReactNode; readonly detail: ReactNode }) {
  return (
    <span className="min-w-0 flex-1">
      <span className={cn(chromeText.sm, 'block truncate font-medium text-ink')}>{title}</span>
      <span className={cn(chromeText.xs, 'block truncate text-ink3')}>{detail}</span>
    </span>
  );
}

export function StageFunnel({ steps }: { readonly steps: readonly FunnelStep[] }) {
  const values = steps.map((step) => step.count);
  return (
    <BreakdownList
      label="Applications per stage"
      rows={steps.map((step) => ({
        key: step.stage,
        name: step.title,
        value: formatCount(step.count),
        share: shareOfMax(step.count, values),
        detail:
          step.ofPrevious === null
            ? undefined
            : `${formatPercent(step.ofPrevious * 100, 0)} of the stage before`,
      }))}
    />
  );
}

export function OpenRoleList({
  postings,
  perRole,
  sampled,
  closingIds,
  today,
}: {
  readonly postings: readonly Posting[];
  readonly perRole:
    | ReadonlyMap<string, { readonly open: number; readonly total: number }>
    | undefined;
  readonly sampled: boolean;
  /** Postings closing within the hub's window. */
  readonly closingIds: ReadonlySet<string>;
  readonly today: string;
}) {
  return (
    <ul className="flex flex-col">
      {postings.map((posting) => {
        const stats = perRole?.get(posting.id);
        const closes = posting.closingDate;
        const passed = closes !== null && closes < today;
        return (
          <li key={posting.id}>
            <Link to={pipelineLink(posting.id)} className={lineClass}>
              <TwoLines
                title={posting.name}
                detail={
                  [posting.department, posting.location].filter(Boolean).join(' · ') ||
                  'No department set'
                }
              />
              {perRole && (!sampled || stats) && (
                <span className={cn(chromeText.xs, 'erp-num shrink-0 text-ink2')}>
                  <span className="block font-semibold text-[var(--eh-ink)]">
                    {`${formatCount(stats?.open ?? 0)} active`}
                  </span>
                  <span className="block text-ink3">{`${formatCount(stats?.total ?? 0)} applied`}</span>
                </span>
              )}
              {closes && (
                <Chip
                  tone={passed ? 'bad' : closingIds.has(posting.id) ? 'warn' : 'muted'}
                  icon={null}
                  className="hidden min-w-[8.5rem] shrink-0 justify-center sm:inline-flex"
                >
                  {passed ? 'Closing date passed' : `Closes ${dayShortLabel(closes)}`}
                </Chip>
              )}
            </Link>
          </li>
        );
      })}
    </ul>
  );
}

export function RecentApplicationList({
  applications,
  postingName,
}: {
  readonly applications: readonly Application[];
  readonly postingName: ReadonlyMap<string, string>;
}) {
  return (
    <ul className="flex flex-col">
      {applications.map((app) => (
        <li key={app.id}>
          <Link to={applicationLink(app.id)} className={lineClass}>
            <TwoLines
              title={app.candidate}
              detail={`${postingName.get(app.postingId) ?? 'Unknown opening'}${
                app.appliedDate ? ` · ${dayShortLabel(app.appliedDate)}` : ''
              }`}
            />
            <Chip tone={stageChipTone(app.status)} icon={null} className="shrink-0">
              {stageTitle(app.status)}
            </Chip>
          </Link>
          {app.fromLinearJobs && (
            <div className="-mt-0.5 pb-1.5">
              <LinearJobsBadge href={app.jobsHref} />
            </div>
          )}
        </li>
      ))}
    </ul>
  );
}

export function LiveInterviewList({
  sessions,
}: {
  readonly sessions: readonly InterviewSession[];
}) {
  return (
    <ul className="flex flex-col">
      {sessions.map((session) => (
        <li key={session.id}>
          <Link to={interviewLink(session.id)} className={lineClass}>
            <span
              aria-hidden="true"
              className="size-2 shrink-0 rounded-full bg-[var(--eh)] shadow-[0_0_0_3px_var(--eh-soft)]"
            />
            <span className={cn(chromeText.sm, 'min-w-0 flex-1 truncate text-ink')}>
              {session.title}
            </span>
            <Timestamp
              value={session.updatedAt}
              show="relative"
              className={cn(chromeText.xs, 'erp-num shrink-0 text-ink3')}
            />
          </Link>
        </li>
      ))}
    </ul>
  );
}
