import type { TemplateDefinition } from '@linearbits/shared/templates';
import type { ErpRecord } from '@erp/kit/entity';
import { fieldDayOf, localDayOf } from '@erp/kit/days';
import { getEntity, listEntities } from '@erp-platform/api/client';
import { recordId, text } from './records';
import { CLIENT } from './templateSpec';
import {
  asHours,
  asPriority,
  dayTag,
  DUE_VARIABLE,
  priorityVariable,
  type ProjectTemplatePayload,
  type ProjectTemplateTask,
  type TaskTemplatePayload,
} from './templatePayloads';

/** A task or a project that exists, read as the start of a template. */
export interface TemplateSource<TPayload> {
  readonly initial: Omit<TemplateDefinition<TPayload>, 'id'>;
  /** Words from the record the editor offers to turn into blanks. */
  readonly known: Readonly<Record<string, string>>;
  /** What was left out, in words for the person. */
  readonly note?: string | undefined;
}

const DAY_MS = 86_400_000;
const PAGE = 200;
const MAX_PAGES = 5;
const ID_CHUNK = 100;

const daysFrom = (start: string, day: string): number =>
  Math.round((Date.parse(day) - Date.parse(start)) / DAY_MS);

async function everyTask(
  filter: Readonly<Record<string, unknown>>,
  fields: readonly string[],
): Promise<{ items: readonly ErpRecord[]; total: number }> {
  const items: ErpRecord[] = [];
  let total = 0;
  for (let page = 1; page <= MAX_PAGES; page++) {
    const result = await listEntities('Task', {
      page,
      size: PAGE,
      sort: 'created_at',
      filter,
      fields,
    });
    items.push(...result.items);
    total = result.total;
    if (result.items.length === 0 || items.length >= total) break;
  }
  return { items, total };
}

const titlesOf = (tasks: readonly ErpRecord[]): readonly string[] =>
  tasks.map((task) => text(task, 'title')).filter(Boolean);

export function taskSource(
  task: ErpRecord,
  subtasks: readonly ErpRecord[],
): TemplateSource<TaskTemplatePayload> {
  const created = localDayOf(task['created_at']);
  const due = localDayOf(task['due_at']);
  const span = created && due ? daysFrom(created, due) : 0;
  const linked = text(task, 'linked_entity_name');
  const isProject = text(task, 'linked_entity_type') === 'Project';
  const person = text(task, 'assigned_to_name');
  return {
    initial: {
      title: text(task, 'title'),
      category: 'general',
      payload: {
        title: text(task, 'title'),
        description: text(task, 'description'),
        checklist: titlesOf(subtasks),
        priority: '{{priority}}',
        due: dayTag(DUE_VARIABLE.key),
        time: '',
        hours: asHours(task['estimated_hours']),
      },
      variables: [
        span > 0 && span <= 365
          ? { ...DUE_VARIABLE, defaultValue: `@today+${span}d` }
          : DUE_VARIABLE,
        priorityVariable(asPriority(task['priority'])),
      ],
    },
    known: {
      ...(linked ? { [isProject ? 'project' : 'client']: linked } : {}),
      ...(person ? { person } : {}),
    },
  };
}

export function projectSource(
  project: ErpRecord,
  tasks: readonly ErpRecord[],
  subtasks: readonly ErpRecord[],
): TemplateSource<ProjectTemplatePayload> {
  const dueDays = tasks.flatMap((task) => localDayOf(task['due_at']) ?? []);
  const start = fieldDayOf(project['start_date']) ?? [...dueDays].sort()[0] ?? null;
  const end = fieldDayOf(project['end_date']);
  const finish = start && end ? daysFrom(start, end) : 0;
  const client = text(project, 'client_name');
  const steps = new Map<string, ErpRecord[]>();
  for (const subtask of subtasks) {
    const parent = text(subtask, 'parent_task_id');
    steps.set(parent, [...(steps.get(parent) ?? []), subtask]);
  }
  const plan = tasks.flatMap((task): ProjectTemplateTask[] => {
    const title = text(task, 'title');
    if (!title) return [];
    const due = localDayOf(task['due_at']);
    return [
      {
        title,
        description: text(task, 'description'),
        checklist: titlesOf(steps.get(recordId(task)) ?? []),
        day: start && due ? daysFrom(start, due) : null,
        priority: asPriority(task['priority']),
        hours: asHours(task['estimated_hours']),
      },
    ];
  });
  return {
    initial: {
      title: text(project, 'name'),
      category: 'people',
      payload: {
        name: text(project, 'name'),
        // The next project is for someone else, so the name never stays in the template.
        client: client ? `{{${CLIENT.key}}}` : '',
        description: text(project, 'description'),
        budget: '',
        priority: '{{priority}}',
        finish: finish > 0 ? { label: 'Finish date', day: finish } : null,
        tasks: plan.sort((a, b) => (a.day ?? Infinity) - (b.day ?? Infinity) || 0),
      },
      variables: [...(client ? [CLIENT] : []), priorityVariable(asPriority(project['priority']))],
    },
    known: client ? { client } : {},
  };
}

export async function loadTaskSource(id: string): Promise<TemplateSource<TaskTemplatePayload>> {
  const [task, subtasks] = await Promise.all([
    getEntity('Task', id),
    everyTask({ parent_task_id: id }, ['id', 'title', 'created_at']),
  ]);
  return taskSource(task, subtasks.items);
}

export async function loadProjectSource(
  id: string,
): Promise<TemplateSource<ProjectTemplatePayload>> {
  const [project, tasks] = await Promise.all([
    getEntity('Project', id),
    everyTask({ linked_entity_type: 'Project', linked_entity_id: id, parent_task_id: null }, [
      'id',
      'title',
      'description',
      'priority',
      'due_at',
      'estimated_hours',
      'created_at',
    ]),
  ]);
  const ids = tasks.items.map(recordId).filter(Boolean);
  const chunks = Array.from({ length: Math.ceil(ids.length / ID_CHUNK) }, (_, index) =>
    ids.slice(index * ID_CHUNK, (index + 1) * ID_CHUNK),
  );
  const subtasks = await Promise.all(
    chunks.map((chunk) =>
      everyTask({ parent_task_id: { $in: chunk } }, [
        'id',
        'title',
        'parent_task_id',
        'created_at',
      ]),
    ),
  );
  const source = projectSource(
    project,
    tasks.items,
    subtasks.flatMap((result) => result.items),
  );
  const left = tasks.total - tasks.items.length;
  return left > 0
    ? { ...source, note: `The first ${tasks.items.length} of ${tasks.total} tasks are included.` }
    : source;
}
