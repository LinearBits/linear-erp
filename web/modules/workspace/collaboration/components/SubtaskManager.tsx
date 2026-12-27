import { useState, type FormEvent } from 'react';
import { CheckCircle2Icon, CircleIcon, PlusIcon, Trash2Icon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  focusRing,
  Meter,
  Skeleton,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { createEntity, deleteEntity, listEntities, updateEntity } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { formatCount } from '@erp/kit/format';
import { errorText, recordId, text } from '../lib/records';

/**
 * Inline subtask checklist for a parent task (ported from archived linear-erp
 * `SubtaskManager.tsx`). Uses real `Task` rows linked by `parent_task_id`.
 */
export function SubtaskManager({ parentTaskId }: { readonly parentTaskId: string }) {
  const can = useErpCan();
  const toast = useToast();
  const canCreate = can('tasks:create');
  const canEdit = can('tasks:edit');
  const canDelete = can('tasks:delete');

  const [title, setTitle] = useState('');
  const [creating, setCreating] = useState(false);
  const [busyId, setBusyId] = useState<string | null>(null);

  const subtasks = useErpResource(`entity:Task:subtasks:${parentTaskId}`, (signal) =>
    listEntities('Task', {
      size: 100,
      sort: 'created_at',
      filter: { parent_task_id: parentTaskId },
      fields: ['id', 'title', 'status', 'priority'],
      signal,
    }),
  );

  const rows: readonly ErpRecord[] = subtasks.data?.items ?? [];
  const completedCount = rows.filter((r) => text(r, 'status').toLowerCase() === 'completed').length;
  const pct = rows.length > 0 ? Math.round((completedCount / rows.length) * 100) : 0;

  const addSubtask = async (event: FormEvent) => {
    event.preventDefault();
    const trimmed = title.trim();
    if (!trimmed || creating || !canCreate) return;
    setCreating(true);
    try {
      await createEntity('Task', {
        title: trimmed,
        parent_task_id: parentTaskId,
        status: 'todo',
      });
      setTitle((now) => (now.trim() === trimmed ? '' : now));
      invalidateErpResources('entity:Task:');
      subtasks.reload();
      toast.push('Subtask added', 'success');
    } catch (err) {
      toast.push(errorText(err, 'Could not add subtask.'), 'error');
    } finally {
      setCreating(false);
    }
  };

  const toggleSubtask = async (row: ErpRecord) => {
    const id = recordId(row);
    if (!id || !canEdit || busyId !== null) return;
    const isDone = text(row, 'status').toLowerCase() === 'completed';
    setBusyId(id);
    try {
      await updateEntity('Task', id, { status: isDone ? 'todo' : 'completed' });
      invalidateErpResources('entity:Task:');
      subtasks.reload();
    } catch (err) {
      toast.push(errorText(err, 'Could not update subtask.'), 'error');
    } finally {
      setBusyId(null);
    }
  };

  const removeSubtask = async (row: ErpRecord) => {
    const id = recordId(row);
    if (!id || !canDelete || busyId !== null) return;
    setBusyId(id);
    try {
      await deleteEntity('Task', id);
      invalidateErpResources('entity:Task:');
      subtasks.reload();
      toast.push('Subtask removed', 'success');
    } catch (err) {
      toast.push(errorText(err, 'Could not remove subtask.'), 'error');
    } finally {
      setBusyId(null);
    }
  };

  return (
    <div className="flex flex-col gap-3">
      {rows.length > 0 && (
        <div className="rounded-[var(--radius)] border border-edge bg-panel2/50 p-2.5">
          <div className={cn(chromeText.xs, 'mb-1.5 flex items-center justify-between text-ink2')}>
            <span className="font-medium">
              {subtasks.data && subtasks.data.total > rows.length
                ? `${formatCount(completedCount)} of the first ${formatCount(rows.length)} completed (${formatCount(subtasks.data.total)} in all)`
                : `${formatCount(completedCount)} of ${formatCount(rows.length)} completed`}
            </span>
            <span className="font-semibold tabular-nums">{pct}%</span>
          </div>
          <Meter value={pct} max={100} tone="good" height={4} label={`${pct}% subtasks done`} />
        </div>
      )}

      {canCreate && (
        <form onSubmit={(e) => void addSubtask(e)} className="flex items-center gap-1.5">
          <TextInput
            aria-label="New subtask title"
            placeholder="Add a subtask…"
            value={title}
            readOnly={creating}
            onChange={(e) => setTitle(e.target.value)}
            className="min-w-0 flex-1"
          />
          <Btn
            type="submit"
            size="sm"
            variant="primary"
            loading={creating}
            disabled={!title.trim()}
            icon={<PlusIcon className="size-3.5" />}
          >
            Add
          </Btn>
        </form>
      )}

      {subtasks.data && subtasks.lastError && (
        <LoadFailed
          quiet
          what="the latest subtasks"
          error={subtasks.lastError}
          onRetry={subtasks.reload}
        />
      )}
      {subtasks.loading && !subtasks.data ? (
        <div className="flex flex-col gap-1.5" aria-busy="true">
          <Skeleton className="h-9 w-full" />
          <Skeleton className="h-9 w-full" />
        </div>
      ) : subtasks.error && !subtasks.data ? (
        <LoadFailed what="the subtasks" error={subtasks.error} onRetry={subtasks.reload} />
      ) : rows.length === 0 ? (
        <p className={cn(chromeText.sm, 'py-4 text-center text-ink3')}>
          No subtasks yet. Break this task into smaller steps above.
        </p>
      ) : (
        <ul
          aria-label="Subtasks"
          className="divide-y divide-edge rounded-[var(--radius)] border border-edge bg-panel"
        >
          {rows.map((row) => {
            const id = recordId(row);
            const done = text(row, 'status').toLowerCase() === 'completed';
            const label = text(row, 'title') || 'Untitled subtask';
            const Icon = done ? CheckCircle2Icon : CircleIcon;
            return (
              <li key={id} className="flex items-center gap-2 px-2.5 py-2">
                <button
                  tabIndex={!canEdit || busyId === id ? -1 : 0}
                  type="button"
                  disabled={!canEdit || busyId === id}
                  aria-pressed={done}
                  aria-label={done ? `Mark ${label} incomplete` : `Mark ${label} complete`}
                  onClick={() => void toggleSubtask(row)}
                  className={cn(
                    focusRing,
                    'grid size-6 shrink-0 place-items-center rounded text-ink3 hover:text-ink disabled:opacity-50',
                    done && 'text-good',
                  )}
                >
                  <Icon aria-hidden="true" className="size-4" />
                </button>
                <span
                  className={cn(
                    chromeText.sm,
                    'min-w-0 flex-1 break-words',
                    done ? 'text-ink3 line-through' : 'text-ink',
                  )}
                >
                  {label}
                </span>
                {canDelete && (
                  <button
                    tabIndex={busyId === id ? -1 : 0}
                    type="button"
                    disabled={busyId === id}
                    aria-label={`Remove subtask ${label}`}
                    onClick={() => void removeSubtask(row)}
                    className={cn(
                      focusRing,
                      'grid size-6 shrink-0 place-items-center rounded text-ink3 hover:bg-badbg hover:text-bad disabled:opacity-50',
                    )}
                  >
                    <Trash2Icon aria-hidden="true" className="size-3.5" />
                  </button>
                )}
              </li>
            );
          })}
        </ul>
      )}
    </div>
  );
}
