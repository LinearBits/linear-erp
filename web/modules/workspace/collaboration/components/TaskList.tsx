import { Link } from 'react-router-dom';
import { ListTodoIcon } from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { formatPercent } from '@erp/kit/format';
import { NoMatches } from '@erp/components/HubParts';
import { ErpEmpty, ErpSection, ErpStack } from '@erp/components/PageKit';
import { progressOf, taskRecordPath, text } from '../lib/records';
import type { TaskGroupColumn } from '../lib/taskBoard';
import {
  Avatar,
  CommentsButton,
  DueChip,
  NobodyAvatar,
  PriorityValue,
  StageLabel,
} from './taskParts';

/**
 * One task as a row: the title (the whole row opens the task), then priority,
 * due date, who holds it (or its stage, when grouped by person) and progress
 * in fixed columns, so rows line up down the list.
 */
function TaskRow({
  task,
  currency,
  showLinked,
  showStatus,
  onOpenComments,
}: {
  readonly task: ErpRecord;
  readonly currency: string | undefined;
  readonly showLinked: boolean;
  readonly showStatus: boolean;
  readonly onOpenComments?: ((task: ErpRecord) => void) | undefined;
}) {
  const assignee = text(task, 'assigned_to_name');
  const linked = showLinked ? text(task, 'linked_entity_name') : '';
  const progress = progressOf(task);
  return (
    <li className="relative flex min-w-0 items-center gap-3 px-[var(--erp-panel-pad,0.75rem)] py-[var(--erp-cell-y,0.5rem)] hover:bg-[var(--eh-soft)]">
      <span className="min-w-0 flex-1">
        <Link
          to={taskRecordPath(String(task.id))}
          className={cn(
            chromeText.sm,
            focusRing,
            "block truncate font-medium text-ink after:absolute after:inset-0 after:content-['']",
          )}
        >
          {text(task, 'title') || 'Untitled task'}
        </Link>
        <span className="flex min-w-0 items-center gap-1.5">
          {linked && <span className={cn(chromeText.xs, 'truncate text-ink3')}>{linked}</span>}
          <span className="md:hidden">
            <DueChip task={task} />
          </span>
        </span>
      </span>
      <span className="hidden w-20 shrink-0 sm:flex">
        <PriorityValue task={task} currency={currency} />
      </span>
      <span className="hidden w-28 shrink-0 md:flex">
        <DueChip task={task} />
      </span>
      <span className="flex w-28 min-w-0 shrink-0 items-center gap-1.5 sm:w-36">
        {showStatus ? (
          <StageLabel task={task} />
        ) : (
          <>
            {assignee ? <Avatar name={assignee} /> : <NobodyAvatar />}
            <span className={cn(chromeText.xs, 'truncate', assignee ? 'text-ink2' : 'text-ink3')}>
              {assignee || 'Unassigned'}
            </span>
          </>
        )}
      </span>
      <span className={cn(chromeText.xs, 'erp-num hidden w-10 shrink-0 text-ink3 lg:block')}>
        {progress > 0 ? formatPercent(progress, 0) : ''}
      </span>
      {onOpenComments && (
        <CommentsButton task={task} onOpen={onOpenComments} className="relative z-[1]" />
      )}
    </li>
  );
}

/**
 * The board's tasks as a list: one foldable group per column (stage or
 * person), each with its count and overdue note. Empty groups are left out.
 */
export function TaskList({
  label,
  idPrefix,
  columns,
  tasks,
  columnOf,
  currency,
  showLinked,
  showStatus,
  onOpenComments,
  query,
  onClearFilters,
}: {
  readonly label: string;
  /** Keeps each group's folded state apart from other groupings on the screen. */
  readonly idPrefix: string;
  readonly columns: readonly TaskGroupColumn[];
  readonly tasks: readonly ErpRecord[];
  readonly columnOf: (task: ErpRecord) => string;
  readonly currency: string | undefined;
  readonly showLinked: boolean;
  readonly showStatus: boolean;
  readonly onOpenComments?: ((task: ErpRecord) => void) | undefined;
  /** The page's search, quoted when no group is left to show. */
  readonly query?: string | undefined;
  /** Clears the page's filters when no group is left to show. */
  readonly onClearFilters?: (() => void) | undefined;
}) {
  const groups = columns
    .map((column) => ({ column, items: tasks.filter((t) => columnOf(t) === column.id) }))
    .filter((group) => group.items.length > 0);

  if (groups.length === 0) {
    const empty = {
      icon: <ListTodoIcon />,
      title: 'No tasks match',
      hint: 'Change the filters above to see more of the work.',
    };
    return onClearFilters ? (
      <NoMatches query={query} onClear={onClearFilters} {...empty} />
    ) : (
      <ErpEmpty className="py-5" {...empty} />
    );
  }

  return (
    <ErpStack tight>
      {groups.map(({ column, items }) => (
        <ErpSection
          key={column.id}
          id={`${idPrefix}-${column.id}`}
          level={3}
          title={
            <span className="inline-flex items-center gap-1.5">
              {column.tone && (
                <span
                  aria-hidden="true"
                  data-tone={column.tone}
                  className="erp-dot size-1.5 rounded-full"
                />
              )}
              {column.title}
            </span>
          }
          count={items.length}
          description={column.meta}
        >
          <ul aria-label={`${label}: ${column.title}`} className="m-0 divide-y divide-edge p-0">
            {items.map((task) => (
              <TaskRow
                key={String(task.id)}
                task={task}
                currency={currency}
                showLinked={showLinked}
                showStatus={showStatus}
                onOpenComments={onOpenComments}
              />
            ))}
          </ul>
        </ErpSection>
      ))}
    </ErpStack>
  );
}
