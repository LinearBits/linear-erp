import {
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
  type FormEvent,
  type ReactNode,
} from 'react';
import { Link } from 'react-router-dom';
import { CircleDotIcon, InfoIcon, PlusIcon, UsersIcon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  Field,
  focusRing,
  INPUT_CLS,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { formatFieldValue, type ErpRecord } from '@erp/kit/entity';
import { formatCount, formatMoney, formatPercent, formatQuantity } from '@erp/kit/format';
import { createEntity } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { ErpSection, useExpandSection } from '@erp/components/PageKit';
import { RefPicker } from '@erp/components/RefPicker';
import { StatusMix } from '@erp/components/charts/StatusMix';
import {
  assigneeOf,
  projectTaskDraft,
  UNASSIGNED,
  type AssigneeColumn,
  type ProjectProgress,
} from '../lib/projectDetail';
import { errorText, fieldIn, projectRecordPath, text } from '../lib/records';
import { TASK_COLUMNS } from '../lib/workBoard';
import { projectsSurface } from '../lib/projects';
import { PRIORITY_OPTIONS } from '../lib/tasks';
import { dueInstant } from '../lib/templatePlan';
import { ListSkeleton } from './ListSkeleton';
import { RecordCommentsPanel } from './RecordCommentsPanel';
import { Avatar, NobodyAvatar } from './taskParts';

const PROGRESS_FIELD = fieldIn(projectsSurface.fields, 'progress');

const PANEL_PAD = 'p-[var(--erp-panel-pad,0.75rem)]';

const ADD_TASK_SECTION = 'add-a-task';

interface TaskDraft {
  readonly title: string;
  readonly priority: string;
  readonly due?: string;
  readonly hours?: string;
  readonly assignee?: string;
}

const EMPTY_DRAFT: TaskDraft = { title: '', priority: 'medium' };

type DraftUpdate = (update: (draft: TaskDraft) => TaskDraft) => void;

/**
 * The add-task draft for one project, kept by the page so it survives the
 * panel being hidden or its section folded; another project starts empty.
 */
export function useTaskDraft(projectId: string): readonly [TaskDraft, DraftUpdate] {
  const [state, setState] = useState({ projectId, draft: EMPTY_DRAFT });
  const draft = state.projectId === projectId ? state.draft : EMPTY_DRAFT;
  useEffect(() => {
    setState((current) =>
      current.projectId === projectId ? current : { projectId, draft: EMPTY_DRAFT },
    );
  }, [projectId]);
  const update = useCallback<DraftUpdate>(
    (change) =>
      setState((current) =>
        current.projectId === projectId ? { projectId, draft: change(current.draft) } : current,
      ),
    [projectId],
  );
  return [draft, update];
}

function AddTaskForm({
  project,
  draft,
  onDraftChange,
  focusRequested,
  onFocused,
}: {
  readonly project: ErpRecord;
  readonly draft: TaskDraft;
  readonly onDraftChange: DraftUpdate;
  readonly focusRequested: boolean;
  readonly onFocused: () => void;
}) {
  const toast = useToast();
  const canAssign = useErpCan()('tasks:assign');
  const titleRef = useRef<HTMLInputElement>(null);
  const [adding, setAdding] = useState(false);
  const { title, priority, due = '', hours = '', assignee = '' } = draft;
  const dueAt = dueInstant(due);
  const invalidHours = hours !== '' && (!Number.isFinite(Number(hours)) || Number(hours) <= 0);
  const blocked = !title.trim() || invalidHours || (due !== '' && !dueAt);

  useEffect(() => {
    if (!focusRequested) return;
    titleRef.current?.focus();
    onFocused();
  }, [focusRequested, onFocused]);

  const addTask = async (event: FormEvent) => {
    event.preventDefault();
    if (blocked || adding) return;
    setAdding(true);
    try {
      await createEntity('Task', {
        ...projectTaskDraft(project, title, priority),
        ...(dueAt ? { due_at: dueAt } : {}),
        ...(hours ? { estimated_hours: Number(hours) } : {}),
        ...(assignee && canAssign ? { assigned_to: assignee } : {}),
      });
      invalidateErpResources('entity:Task:');
      // The title stays editable while the task is added: keep a title typed meanwhile.
      onDraftChange((d) => {
        if (d === draft) return { ...EMPTY_DRAFT, priority };
        return d.title === title ? { ...d, title: '' } : d;
      });
      toast.push('Task added', 'success');
      titleRef.current?.focus();
    } catch (err) {
      toast.push(errorText(err, 'Could not add the task.'), 'error');
    } finally {
      setAdding(false);
    }
  };

  return (
    <form className="flex flex-col gap-2" data-print="hide" onSubmit={(e) => void addTask(e)}>
      <TextInput
        ref={titleRef}
        aria-label="Task title"
        placeholder="What needs doing?"
        value={title}
        maxLength={200}
        onChange={(e) => {
          const next = e.target.value;
          onDraftChange((d) => ({ ...d, title: next }));
        }}
      />
      {canAssign && (
        <Field label="Assign to" dense>
          <RefPicker
            entity="AssignableMember"
            name="assigned_to"
            label="Assign to"
            value={assignee}
            onChange={(next) => onDraftChange((d) => ({ ...d, assignee: next }))}
            placeholder="Search people"
            allowCreate={false}
          />
        </Field>
      )}
      <Field label="Due date" hint="Due at 17:00 in the company time zone." dense>
        <TextInput
          type="date"
          value={due}
          onChange={(event) => {
            const next = event.target.value;
            onDraftChange((d) => ({ ...d, due: next }));
          }}
        />
      </Field>
      <Field
        label="Estimated hours"
        dense
        error={invalidHours ? 'Enter a positive estimate.' : undefined}
      >
        <TextInput
          type="number"
          inputMode="decimal"
          min="0"
          step="any"
          value={hours}
          onChange={(event) => {
            const next = event.target.value;
            onDraftChange((d) => ({ ...d, hours: next }));
          }}
        />
      </Field>
      <span className="flex gap-2">
        <select
          aria-label="Priority"
          className={cn(INPUT_CLS, 'erp-select')}
          value={priority}
          onChange={(e) => {
            const next = e.target.value;
            onDraftChange((d) => ({ ...d, priority: next }));
          }}
        >
          {PRIORITY_OPTIONS.map((o) => (
            <option key={o.value} value={o.value}>
              {o.label}
            </option>
          ))}
        </select>
        <Btn
          type="submit"
          variant="primary"
          icon={<PlusIcon className="size-3.5" />}
          loading={adding}
          disabled={blocked}
        >
          Add
        </Btn>
      </span>
    </form>
  );
}

function DetailRow({ label, children }: { readonly label: string; readonly children: ReactNode }) {
  return (
    <div className="flex min-w-0 items-baseline justify-between gap-3">
      <dt className="text-ink3">{label}</dt>
      <dd className="erp-num m-0 min-w-0 truncate text-ink">{children}</dd>
    </div>
  );
}

/**
 * The side of a project's page: a quick task form, its tasks by stage, the
 * people holding them, the record's details, and the project's discussion.
 */
export function ProjectInspector({
  project,
  tasks,
  progress,
  people,
  currency,
  refLabels,
  tasksLoading,
  tasksFailed,
  draft,
  onDraftChange,
  focusAdd,
  onAddFocused,
  onDiscussionDirtyChange,
}: {
  readonly project: ErpRecord;
  readonly tasks: readonly ErpRecord[];
  readonly progress: ProjectProgress;
  readonly people: readonly AssigneeColumn[];
  readonly currency: string | undefined;
  readonly refLabels: ReadonlyMap<string, string>;
  /** The tasks have not arrived yet: the stage and people sections show placeholders. */
  readonly tasksLoading: boolean;
  /** The tasks could not load: the stage and people sections say so instead of zeros. */
  readonly tasksFailed: boolean;
  readonly draft: TaskDraft;
  readonly onDraftChange: DraftUpdate;
  /** Opens the add-task section and moves focus to the task title once it shows. */
  readonly focusAdd: boolean;
  readonly onAddFocused: () => void;
  /** Told while the project discussion holds an unsaved comment (a stable callback). */
  readonly onDiscussionDirtyChange?: ((dirty: boolean) => void) | undefined;
}) {
  const can = useErpCan();
  const mayAdd = can('tasks:create');
  const expandSection = useExpandSection();
  const id = String(project.id);

  useEffect(() => {
    if (focusAdd && mayAdd) expandSection(ADD_TASK_SECTION);
  }, [focusAdd, mayAdd, expandSection]);

  const held = useMemo(() => {
    const counts = new Map<string, number>();
    for (const task of tasks) {
      const who = assigneeOf(task);
      counts.set(who, (counts.get(who) ?? 0) + 1);
    }
    return counts;
  }, [tasks]);
  const holders = people.filter((p) => p.id !== UNASSIGNED || p.open > 0);
  const budget = Number(project['budget']);
  const client = text(project, 'client_name');
  const ctx = { refLabels, fallbackCurrency: currency };
  const tasksReady = !tasksLoading && !tasksFailed;
  const tasksNote = (loadingLabel: string, className?: string) =>
    tasksLoading ? (
      <ListSkeleton label={loadingLabel} rows={2} rowClassName="h-5" className={className} />
    ) : (
      <p className={cn(chromeText.xs, 'text-ink3', className)}>The tasks could not load.</p>
    );

  return (
    <div className="flex flex-col">
      {mayAdd && (
        <ErpSection id={ADD_TASK_SECTION} title="Add a task" icon={PlusIcon} level={3} padded flush>
          <AddTaskForm
            project={project}
            draft={draft}
            onDraftChange={onDraftChange}
            focusRequested={focusAdd}
            onFocused={onAddFocused}
          />
        </ErpSection>
      )}

      <ErpSection title="By stage" icon={CircleDotIcon} level={3} padded flush>
        {!tasksReady ? (
          tasksNote('Loading tasks by stage')
        ) : (
          <>
            <StatusMix
              label="Tasks by stage"
              parts={TASK_COLUMNS.map((c) => ({
                key: c.id,
                label: c.title,
                count: progress.byStatus[c.id] ?? 0,
                tone: c.tone,
              }))}
            />
            {(progress.estimatedHours > 0 || progress.actualHours > 0) && (
              <p className={cn(chromeText.xs, 'mt-2 text-ink3')}>
                {`${formatQuantity(progress.estimatedHours)} h estimated · ${formatQuantity(progress.actualHours)} h logged`}
                {progress.hoursPercent !== null &&
                  ` · ${formatPercent(progress.hoursPercent, 0)} of the estimate done`}
              </p>
            )}
          </>
        )}
      </ErpSection>

      <ErpSection
        title="People"
        icon={UsersIcon}
        level={3}
        {...(tasksReady && holders.length > 0 ? { count: holders.length } : {})}
        flush
      >
        {!tasksReady ? (
          tasksNote('Loading people', PANEL_PAD)
        ) : holders.length === 0 ? (
          <p className={cn(chromeText.xs, PANEL_PAD, 'text-ink3')}>Nobody holds a task yet.</p>
        ) : (
          <ul className="m-0 flex flex-col gap-1 p-2">
            {holders.map((p) => {
              const done = (held.get(p.id) ?? 0) - p.open;
              return (
                <li key={p.id} className="flex items-center gap-2 px-1 py-0.5">
                  {p.id === UNASSIGNED ? <NobodyAvatar /> : <Avatar name={p.title} />}
                  <span className={cn(chromeText.sm, 'min-w-0 flex-1 truncate text-ink')}>
                    {p.title}
                  </span>
                  <span className={cn(chromeText.xs, 'erp-num shrink-0 text-ink3')}>
                    {`${formatCount(p.open)} open · ${formatCount(done)} done`}
                  </span>
                </li>
              );
            })}
          </ul>
        )}
      </ErpSection>

      <ErpSection title="Details" icon={InfoIcon} level={3} flush>
        <dl
          className={cn(chromeText.sm, 'm-0 flex flex-col gap-1 p-[var(--erp-panel-pad,0.75rem)]')}
        >
          <DetailRow label="Budget">
            {Number.isFinite(budget) && budget > 0 ? formatMoney(budget, currency) : '—'}
          </DetailRow>
          <DetailRow label="Progress set">
            {formatFieldValue(PROGRESS_FIELD, project, ctx) || '—'}
          </DetailRow>
          <DetailRow label="Client">{client || 'Internal'}</DetailRow>
        </dl>
        <p
          className={cn(
            chromeText.xs,
            'border-t border-edge px-[var(--erp-panel-pad,0.75rem)] py-2 text-ink3',
          )}
        >
          <Link
            to={projectRecordPath(id)}
            className={cn(focusRing, 'text-[var(--eh-ink)] hover:underline')}
          >
            Open the project record
          </Link>{' '}
          to change its details, start, pause or complete it.
        </p>
      </ErpSection>

      <RecordCommentsPanel
        key={id}
        entityType="project"
        entityId={id}
        title="Project discussion"
        level={3}
        flush
        onDirtyChange={onDiscussionDirtyChange}
      />
    </div>
  );
}
