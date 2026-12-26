import { Link } from 'react-router-dom';
import { chromeText, cn, focusRing, Meter } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { formatPercent } from '@erp/kit/format';
import { progressOf, taskRecordPath, text } from '../lib/records';
import { Avatar, CommentsButton, DueChip, PriorityValue, StageLabel } from './taskParts';

/**
 * A task on a board: title (opens the task), priority, due chip, the person
 * holding it, and progress. On a board grouped by person the status shows
 * instead of the avatar.
 */
export function TaskCard({
  task,
  currency,
  showLinked = true,
  showStatus = false,
  onOpenComments,
}: {
  readonly task: ErpRecord;
  readonly currency: string | undefined;
  readonly showLinked?: boolean;
  readonly showStatus?: boolean;
  readonly onOpenComments?: ((task: ErpRecord) => void) | undefined;
}) {
  const assignee = text(task, 'assigned_to_name');
  const progress = progressOf(task);
  const linked = text(task, 'linked_entity_name');
  return (
    <div className="flex min-w-0 flex-col gap-1.5">
      <Link
        to={taskRecordPath(String(task.id))}
        className={cn(
          chromeText.sm,
          focusRing,
          'line-clamp-2 font-medium break-words text-ink hover:underline',
        )}
      >
        {text(task, 'title') || 'Untitled task'}
      </Link>
      {linked && showLinked && (
        <span className={cn(chromeText.xs, 'truncate text-ink3')}>{linked}</span>
      )}
      <div className="flex flex-wrap items-center gap-1">
        <PriorityValue task={task} currency={currency} />
        <DueChip task={task} />
        {showStatus && <StageLabel task={task} className="ms-auto" />}
        {!showStatus && assignee && (
          <span className="ms-auto">
            <Avatar name={assignee} />
            <span className="sr-only">{`Assigned to ${assignee}`}</span>
          </span>
        )}
        {onOpenComments && (
          <CommentsButton
            task={task}
            onOpen={onOpenComments}
            className={showStatus || !assignee ? 'ms-auto' : undefined}
          />
        )}
      </div>
      {progress > 0 && progress < 100 && (
        <Meter
          value={progress}
          max={100}
          tone="accent"
          height={3}
          label={`${formatPercent(progress, 0)} done`}
        />
      )}
    </div>
  );
}
