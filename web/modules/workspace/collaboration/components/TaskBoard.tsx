import { useMemo, useRef, useState } from 'react';
import { useToast } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { getEntity, updateEntity } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { ErpBoard } from '@erp/components/ErpBoard';
import { NoMatches } from '@erp/components/HubParts';
import { Segments } from '@erp/components/Segments';
import { Sheet } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { undoableEdit } from '@erp/hooks/undoableEdit';
import { useErpUndo } from '@erp/hooks/useErpUndo';
import type { AssigneeColumn } from '../lib/projectDetail';
import { errorText, recordId, text } from '../lib/records';
import {
  planTaskMove,
  taskColumnOf,
  taskGroupColumns,
  type TaskGrouping,
  type TaskView,
} from '../lib/taskBoard';
import { ListSkeleton } from './ListSkeleton';
import { RecordCommentsPanel } from './RecordCommentsPanel';
import { SubtaskManager } from './SubtaskManager';
import { TaskCard } from './TaskCard';
import { TaskList } from './TaskList';
import { SaveAsTemplateButton } from './templates/TemplateButtons';
import { TimeTracker } from './TimeTracker';

type TaskSheetTab = 'discussion' | 'subtasks' | 'time';

/**
 * A set of tasks as a kanban board or a grouped list, by stage or by person.
 * On the board, cards move by drag or their own menu (re-staging or
 * reassigning the task); either view opens a task's discussion in a sheet.
 * A link names the task whose discussion opens (`?task=<id>`, with
 * `&comment=<id>` to point at one comment), as a mention notification does.
 */
export function TaskBoard({
  label,
  view,
  grouping,
  tasks,
  people,
  hideCompleted,
  loading,
  currency,
  showLinked,
  showSheetSubtitle = false,
  query,
  onClearFilters,
}: {
  /** "Tasks" or "Project tasks"; the board is named "<label> by stage". */
  readonly label: string;
  readonly view: TaskView;
  readonly grouping: TaskGrouping;
  /** The tasks to show, already filtered and sorted. */
  readonly tasks: readonly ErpRecord[];
  /** Everyone holding a task, from all of them (`assigneeColumns`). */
  readonly people: readonly AssigneeColumn[];
  readonly hideCompleted: boolean;
  readonly loading: boolean;
  readonly currency: string | undefined;
  readonly showLinked: boolean;
  /** Names what the task is linked to under the discussion's title. */
  readonly showSheetSubtitle?: boolean;
  /** The page's search, quoted when the filters leave nothing to show. */
  readonly query?: string | undefined;
  /** Clears the page's filters when they leave nothing to show. */
  readonly onClearFilters?: (() => void) | undefined;
}) {
  const can = useErpCan();
  const toast = useToast();
  const { pushUndo, versions } = useErpUndo();
  const [commentTask, setCommentTask] = useState<ErpRecord | null>(null);
  const canComments = can('comment:view');
  const [sheetTab, setSheetTab] = useState<TaskSheetTab>(() =>
    canComments ? 'discussion' : 'subtasks',
  );
  const [linkedTaskId, setLinkedTaskId] = useQueryParam('task', '');
  const linkedId = canComments ? linkedTaskId : '';
  const listedLinked = linkedId ? tasks.find((task) => recordId(task) === linkedId) : undefined;
  const fetchedLinked = useErpResource(
    linkedId && !listedLinked ? `entity:Task:discuss:${linkedId}` : null,
    (signal) => getEntity('Task', linkedId, signal),
  );
  const discussed: ErpRecord | null =
    commentTask ?? (linkedId ? (listedLinked ?? fetchedLinked.data ?? { id: linkedId }) : null);
  const [discussionDirty, setDiscussionDirty] = useState(false);
  const { guard, prompt } = useUnsavedChanges(discussionDirty, {
    title: 'Discard your comment?',
    body: 'What you wrote in this discussion has not been posted or saved.',
  });
  const columns = useMemo(
    () => taskGroupColumns(grouping, tasks, people, { hideCompleted }),
    [grouping, tasks, people, hideCompleted],
  );
  const columnOf = taskColumnOf(grouping);
  const byPerson = grouping === 'assignee';
  const openComments =
    canComments || can('tasks:view')
      ? (task: ErpRecord) => {
          setSheetTab(canComments ? 'discussion' : 'subtasks');
          setCommentTask(task);
        }
      : undefined;
  const noMatches =
    onClearFilters && !loading && tasks.length === 0 ? (
      <NoMatches query={query} onClear={onClearFilters} />
    ) : null;

  const moving = useRef(new Set<string>());

  const move = async (task: ErpRecord, to: string) => {
    const id = recordId(task);
    if (!id || moving.current.has(id)) return;
    const plan = planTaskMove(grouping, to, people);
    const priorPatch: Record<string, unknown> = {};
    for (const key of Object.keys(plan.patch)) {
      priorPatch[key] = task[key] ?? null;
    }
    const expectedUpdatedAt =
      typeof task['updated_at'] === 'string' && task['updated_at'] ? task['updated_at'] : undefined;
    moving.current.add(id);
    try {
      const saved =
        expectedUpdatedAt !== undefined
          ? await updateEntity('Task', id, plan.patch, expectedUpdatedAt)
          : await updateEntity('Task', id, plan.patch);
      invalidateErpResources('entity:Task:');
      toast.push(plan.done, 'success');
      pushUndo({
        label: plan.done,
        ...undoableEdit({
          versions,
          entity: 'Task',
          id,
          edited: task,
          saved,
          before: priorPatch,
          after: plan.patch,
          onWritten: () => invalidateErpResources('entity:Task:'),
        }),
      });
    } catch (err) {
      // The card's column follows the record, so a refused move leaves it where it was.
      toast.push(errorText(err, plan.failed), 'error');
    } finally {
      moving.current.delete(id);
    }
  };

  const sheetTitle = (discussed && text(discussed, 'title')) || 'Task discussion';
  const sheetSubtitle =
    (discussed && showSheetSubtitle && text(discussed, 'linked_entity_name')) || undefined;

  const closeDiscussion = () =>
    guard(() => {
      setCommentTask(null);
      if (linkedTaskId) setLinkedTaskId(null, { resets: ['comment'] });
    });

  return (
    <>
      {view === 'list' ? (
        loading ? (
          <ListSkeleton label="Loading tasks" rows={5} />
        ) : noMatches ? (
          noMatches
        ) : (
          <TaskList
            label={label}
            idPrefix={`list-${grouping}`}
            columns={columns}
            tasks={tasks}
            columnOf={columnOf}
            currency={currency}
            showLinked={showLinked}
            showStatus={byPerson}
            onOpenComments={openComments}
            query={query}
            onClearFilters={onClearFilters}
          />
        )
      ) : (
        <>
          {noMatches}
          <ErpBoard
            label={`${label} by ${byPerson ? 'person' : 'stage'}`}
            columns={columns}
            items={tasks}
            itemKey={(task) => String(task.id)}
            columnOf={columnOf}
            loading={loading}
            emptyColumn="No tasks"
            {...(can('tasks:edit') ? { onMove: move } : {})}
            renderCard={(task) => (
              <TaskCard
                task={task}
                currency={currency}
                showLinked={showLinked}
                showStatus={byPerson}
                onOpenComments={openComments}
              />
            )}
          />
        </>
      )}
      <Sheet
        open={discussed !== null}
        onClose={closeDiscussion}
        title={sheetTitle}
        subtitle={sheetSubtitle}
      >
        {discussed && (
          <div className="flex flex-col gap-3">
            <Segments<TaskSheetTab>
              label="Task workspace"
              value={sheetTab}
              onChange={(next) => {
                if (sheetTab === 'discussion' && discussionDirty) {
                  guard(() => setSheetTab(next));
                } else {
                  setSheetTab(next);
                }
              }}
              options={[
                ...(canComments ? ([{ value: 'discussion', label: 'Discussion' }] as const) : []),
                { value: 'subtasks', label: 'Subtasks' },
                { value: 'time', label: 'Time logs' },
              ]}
            />
            {sheetTab === 'discussion' && canComments && (
              <RecordCommentsPanel
                key={String(discussed.id)}
                entityType="task"
                entityId={String(discussed.id)}
                embedded
                onDirtyChange={setDiscussionDirty}
              />
            )}
            {sheetTab === 'subtasks' && (
              <SubtaskManager key={String(discussed.id)} parentTaskId={String(discussed.id)} />
            )}
            {sheetTab === 'time' && (
              <TimeTracker key={String(discussed.id)} taskId={String(discussed.id)} />
            )}
            {can('tasks:create') && (
              <div className="border-t border-edge pt-3">
                <SaveAsTemplateButton
                  key={String(discussed.id)}
                  kind="task"
                  id={String(discussed.id)}
                />
              </div>
            )}
          </div>
        )}
      </Sheet>
      {prompt}
    </>
  );
}
