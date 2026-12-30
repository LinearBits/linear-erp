import { useState, type FormEvent } from 'react';
import { CheckCircle2Icon, CircleIcon, PencilIcon, PlusIcon, Trash2Icon } from 'lucide-react';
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
import { ErpSwitch } from '@erp/components/PageKit';
import { ConfirmDialog } from '@erp/components/Sheet';
import { formatCount } from '@erp/kit/format';
import { errorText, recordId, text } from '../lib/records';
import { taskMovePatch } from '../lib/workBoard';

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
  const [openOnly, setOpenOnly] = useState(false);
  const [editing, setEditing] = useState<{ id: string; title: string } | null>(null);
  const [pendingDelete, setPendingDelete] = useState<ErpRecord | null>(null);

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
  const visible = openOnly
    ? rows.filter((row) => text(row, 'status').toLowerCase() !== 'completed')
    : rows;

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
      await updateEntity('Task', id, taskMovePatch(isDone ? 'todo' : 'completed'));
      invalidateErpResources('entity:Task:');
      subtasks.reload();
    } catch (err) {
      toast.push(errorText(err, 'Could not update subtask.'), 'error');
    } finally {
      setBusyId(null);
    }
  };

  const rename = async (event: FormEvent) => {
    event.preventDefault();
    if (!editing || !editing.title.trim() || !canEdit || busyId) return;
    setBusyId(editing.id);
    try {
      await updateEntity('Task', editing.id, { title: editing.title.trim() });
      setEditing(null);
      invalidateErpResources('entity:Task:');
      subtasks.reload();
    } catch (err) {
      toast.push(errorText(err, 'Could not rename subtask.'), 'error');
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
      setPendingDelete(null);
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
          <div className="mt-2">
            <ErpSwitch
              label="Hide completed"
              checked={openOnly}
              onChange={setOpenOnly}
              disabled={editing !== null}
            />
          </div>
        </div>
      )}

      {canCreate && (
        <form onSubmit={(e) => void addSubtask(e)} className="flex items-center gap-1.5">
          <TextInput
            aria-label="New subtask title"
            placeholder="Add a subtask…"
            value={title}
            maxLength={200}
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
          {canCreate
            ? 'No subtasks yet. Break this task into smaller steps above.'
            : 'No subtasks yet.'}
        </p>
      ) : visible.length === 0 ? (
        <p className={cn(chromeText.sm, 'py-4 text-center text-ink3')}>
          All loaded subtasks are complete.
        </p>
      ) : (
        <ul
          aria-label="Subtasks"
          className="divide-y divide-edge rounded-[var(--radius)] border border-edge bg-panel"
        >
          {visible.map((row) => {
            const id = recordId(row);
            const done = text(row, 'status').toLowerCase() === 'completed';
            const label = text(row, 'title') || 'Untitled subtask';
            const Icon = done ? CheckCircle2Icon : CircleIcon;
            if (canEdit && editing?.id === id) {
              return (
                <li key={id} className="px-2.5 py-2">
                  <form onSubmit={(event) => void rename(event)} className="flex flex-wrap gap-2">
                    <TextInput
                      autoFocus
                      className="min-w-0 flex-1"
                      aria-label="Subtask title"
                      value={editing.title}
                      maxLength={200}
                      readOnly={busyId !== null}
                      onChange={(event) => setEditing({ id, title: event.target.value })}
                      onKeyDown={(event) => {
                        if (event.key === 'Escape' && !busyId) {
                          event.stopPropagation();
                          setEditing(null);
                        }
                      }}
                    />
                    <Btn
                      size="xs"
                      type="submit"
                      loading={busyId === id}
                      disabled={!editing.title.trim()}
                    >
                      Save
                    </Btn>
                    <Btn
                      size="xs"
                      type="button"
                      variant="quiet"
                      disabled={busyId !== null}
                      onClick={() => setEditing(null)}
                    >
                      Cancel
                    </Btn>
                  </form>
                </li>
              );
            }
            return (
              <li key={id} className="flex items-center gap-2 px-2.5 py-2">
                <button
                  tabIndex={!canEdit || busyId !== null ? -1 : 0}
                  type="button"
                  disabled={!canEdit || busyId !== null}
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
                {canEdit && (
                  <Btn
                    size="xs"
                    variant="ghost"
                    aria-label={`Rename subtask ${label}`}
                    disabled={busyId !== null || editing !== null}
                    onClick={() => setEditing({ id, title: text(row, 'title') })}
                    icon={<PencilIcon className="size-3.5" />}
                  />
                )}
                {canDelete && (
                  <button
                    tabIndex={busyId !== null ? -1 : 0}
                    type="button"
                    disabled={busyId !== null}
                    aria-label={`Remove subtask ${label}`}
                    onClick={() => setPendingDelete(row)}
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
      <ConfirmDialog
        open={pendingDelete !== null && canDelete}
        title="Remove this subtask?"
        body={pendingDelete ? text(pendingDelete, 'title') : ''}
        confirmLabel="Remove"
        busy={busyId !== null}
        onConfirm={() => {
          if (pendingDelete) void removeSubtask(pendingDelete);
        }}
        onClose={() => setPendingDelete(null)}
      />
    </div>
  );
}
