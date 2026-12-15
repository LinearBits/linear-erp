import type { ReactNode } from 'react';
import { Chip, chromeText, cn } from '@linearbits/sdk/ui';
import { humanize } from '@erp/kit/entity';
import type { WorkflowRevision } from '../lib/workflowApi';
import { Timestamp } from '@erp/components/Timestamp';

/** Saved versions, newest first as the server lists them, each with an optional action. */
export function RevisionList({
  revisions,
  action,
  className,
}: {
  readonly revisions: readonly WorkflowRevision[];
  readonly action?: ((revision: WorkflowRevision) => ReactNode) | undefined;
  readonly className?: string | undefined;
}) {
  return (
    <ul aria-label="Revisions" className={cn('divide-y divide-edge', className)}>
      {revisions.map((rev) => {
        return (
          <li
            key={rev.id}
            className="flex flex-wrap items-center justify-between gap-2 px-3 py-2.5"
          >
            <div className="min-w-0">
              <div className="flex items-center gap-2">
                <span className={cn(chromeText.sm, 'font-mono font-medium text-ink tabular-nums')}>
                  v{rev.version}
                </span>
                <Chip tone={rev.status === 'published' ? 'good' : 'default'} icon={null}>
                  {humanize(rev.status)}
                </Chip>
              </div>
              <p className={cn(chromeText.xs, 'mt-0.5 text-ink3')}>
                {rev.summary}
                {rev.createdAt && (
                  <>
                    {' · '}
                    <Timestamp value={rev.createdAt} />
                  </>
                )}
              </p>
            </div>
            {action?.(rev)}
          </li>
        );
      })}
    </ul>
  );
}
