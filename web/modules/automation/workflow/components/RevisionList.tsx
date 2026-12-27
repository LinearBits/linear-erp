import type { ReactNode } from 'react';
import { Chip, chromeText, cn } from '@linearbits/sdk/ui';
import { Timestamp } from '@erp/components/Timestamp';
import { humanize } from '@erp/kit/entity';
import type { WorkflowRevision } from '../lib/workflowApi';

const STATUS_WORDS: Readonly<Record<string, string>> = {
  published: 'Published',
  superseded: 'Replaced',
  pending_approval: 'Waits for approval',
  rejected: 'Sent back',
};

/** What the server writes when nobody said what changed. */
const NOTHING_SAID: ReadonlySet<string> = new Set([
  'Submit workflow for approval',
  'Submit for approval',
  'Saved workflow version',
]);

export const changeWords = (summary: string): string => (NOTHING_SAID.has(summary) ? '' : summary);

/** Saved versions, newest first as the server lists them, each with an optional action. */
export function RevisionList({
  revisions,
  names,
  action,
  className,
}: {
  readonly revisions: readonly WorkflowRevision[];
  /** The names of the people who sent them, by id, for those the server does not name. */
  readonly names?: ReadonlyMap<string, string> | undefined;
  readonly action?: ((revision: WorkflowRevision) => ReactNode) | undefined;
  readonly className?: string | undefined;
}) {
  return (
    <ul aria-label="Versions" className={cn('divide-y divide-edge', className)}>
      {revisions.map((rev) => {
        const by =
          rev.submittedByName ?? (rev.submittedBy ? names?.get(rev.submittedBy) : undefined);
        const summary = changeWords(rev.summary);
        const people = [
          by && `by ${by}`,
          rev.decidedByName &&
            `${rev.status === 'rejected' ? 'sent back' : 'approved'} by ${rev.decidedByName}`,
        ]
          .filter(Boolean)
          .join(' · ');
        const said = summary
          ? [summary, people].filter(Boolean).join(' · ')
          : people.charAt(0).toUpperCase() + people.slice(1);
        return (
          <li
            key={rev.id}
            className="flex flex-wrap items-center justify-between gap-2 px-3 py-2.5"
          >
            <div className="min-w-0">
              <div className="flex items-center gap-2">
                <span className={cn(chromeText.sm, 'font-medium text-ink tabular-nums')}>
                  Version {rev.version}
                </span>
                <Chip
                  tone={
                    rev.status === 'published'
                      ? 'good'
                      : rev.status === 'pending_approval'
                        ? 'warn'
                        : 'default'
                  }
                  icon={null}
                >
                  {rev.takenBack
                    ? 'Taken back'
                    : (STATUS_WORDS[rev.status] ?? humanize(rev.status))}
                </Chip>
              </div>
              <p className={cn(chromeText.xs, 'mt-0.5 text-ink3')}>
                {said}
                {rev.createdAt && (
                  <>
                    {said && ' · '}
                    <Timestamp value={rev.createdAt} />
                  </>
                )}
              </p>
              {rev.rejectionReason && (
                <p className={cn(chromeText.xs, 'mt-0.5 text-ink2')}>“{rev.rejectionReason}”</p>
              )}
            </div>
            {action?.(rev)}
          </li>
        );
      })}
    </ul>
  );
}
