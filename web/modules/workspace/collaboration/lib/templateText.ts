import { templateVariables } from '@linearbits/shared/templates';
import type { TemplateDefinition, TemplateVariable } from '@linearbits/shared/templates';
import type { TemplateTextPart } from '@linearbits/shared/templates/ui';
import {
  CLIENT,
  date,
  PROJECT_TEMPLATE_CATEGORIES,
  TASK_TEMPLATE_CATEGORIES,
} from './templateSpec';
import {
  dayTag,
  DUE_VARIABLE,
  FINISH_KEY,
  priorityVariable,
  readProjectPayload,
  readTaskPayload,
  START_KEY,
  type ProjectTemplatePayload,
  type ProjectTemplateTask,
  type TaskTemplatePayload,
} from './templatePayloads';

/** A template as the plain text the shared editor changes, and back. */
export interface TemplateCodec<TPayload> {
  /** The library surface its saved templates live in. */
  readonly surface: string;
  readonly noun: string;
  readonly parts: readonly TemplateTextPart[];
  readonly categories: readonly { readonly id: string; readonly label: string }[];
  readonly suggested: readonly TemplateVariable[];
  readonly blank: Pick<TemplateDefinition<TPayload>, 'payload' | 'variables'>;
  read(value: unknown): TPayload;
  toText(payload: TPayload): Readonly<Record<string, string>>;
  /** What the text does not show, such as hours, stays as it was in `base`. */
  fromText(text: Readonly<Record<string, string>>, base: TPayload): TPayload;
  /** Why the text cannot be kept, in words for the person. */
  problem(payload: TPayload): string | null;
}

const BULLET = /^\s*(?:[-*•]|\d+[.)])\s+(?:\[[ xX]\]\s*)?/;
const DAY_LINE = /^\s*day\s+(-?\d{1,4})\s*[:.)]\s*(.+)$/i;

const lines = (text: string): string[] =>
  text
    .split('\n')
    .map((line) => line.trim())
    .filter(Boolean);

export const TASK_CODEC: TemplateCodec<TaskTemplatePayload> = {
  surface: 'tasks',
  noun: 'task',
  parts: [
    { key: 'title', label: 'Task', placeholder: 'Call {{client}} about the delivery' },
    {
      key: 'checklist',
      label: 'Steps, one on each line',
      multiline: true,
      placeholder: 'Check the order\nCall the driver\nTell the client the new time',
      optional: true,
    },
    {
      key: 'description',
      label: 'Description',
      multiline: true,
      placeholder: 'Client: {{client}}\nOrder: {{order_number}}',
      optional: true,
    },
  ],
  categories: TASK_TEMPLATE_CATEGORIES,
  suggested: [CLIENT, DUE_VARIABLE],
  blank: {
    payload: {
      title: '',
      description: '',
      checklist: [],
      priority: '{{priority}}',
      due: dayTag(DUE_VARIABLE.key),
      time: '',
      hours: null,
    },
    variables: [DUE_VARIABLE, priorityVariable()],
  },
  read: readTaskPayload,
  toText: (payload) => ({
    title: payload.title,
    checklist: payload.checklist.join('\n'),
    description: payload.description,
  }),
  fromText: (text, base) => ({
    ...base,
    title: (text['title'] ?? '').trim(),
    description: (text['description'] ?? '').trim(),
    checklist: lines(text['checklist'] ?? '').map((line) => line.replace(BULLET, '')),
  }),
  problem: (payload) => (payload.title ? null : 'Write the task first. It becomes the title.'),
};

/** "Day 1: Sign the lease", with a "- " line for each step under it. */
export function planToText(tasks: readonly ProjectTemplateTask[]): string {
  return tasks
    .map((task) =>
      [
        task.day === null ? task.title : `Day ${task.day + 1}: ${task.title}`,
        ...task.checklist.map((item) => `- ${item}`),
      ].join('\n'),
    )
    .join('\n');
}

export function planFromText(
  text: string,
  base: readonly ProjectTemplateTask[] = [],
): readonly ProjectTemplateTask[] {
  const known = new Map(base.map((task) => [task.title.toLowerCase(), task]));
  const tasks: { title: string; day: number | null; checklist: string[] }[] = [];
  for (const line of lines(text)) {
    const last = tasks.at(-1);
    if (last && BULLET.test(line)) {
      last.checklist.push(line.replace(BULLET, ''));
      continue;
    }
    const day = DAY_LINE.exec(line);
    tasks.push({
      title: (day?.[2] ?? line.replace(BULLET, '')).trim(),
      day: day ? Number(day[1]) - 1 : null,
      checklist: [],
    });
  }
  return tasks.map((task) => {
    const before = known.get(task.title.toLowerCase());
    return {
      ...task,
      description: before?.description ?? '',
      priority: before?.priority ?? 'medium',
      hours: before?.hours ?? null,
    };
  });
}

/** The finish follows its task: "Opening day" moved to day 40 opens on day 40. */
function movedFinish(
  base: ProjectTemplatePayload,
  tasks: readonly ProjectTemplateTask[],
): ProjectTemplatePayload['finish'] {
  const { finish } = base;
  if (!finish) return null;
  const marker = base.tasks.find((task) => task.day === finish.day);
  const day = tasks.find((task) => task.title === marker?.title)?.day;
  return typeof day === 'number' && day > 0 ? { ...finish, day } : finish;
}

export const PROJECT_CODEC: TemplateCodec<ProjectTemplatePayload> = {
  surface: 'projects',
  noun: 'project',
  parts: [
    { key: 'name', label: 'Project', placeholder: 'Website for {{client}}' },
    { key: 'client', label: 'Client', placeholder: '{{client}}', optional: true },
    {
      key: 'tasks',
      label: 'Tasks. Day 1 is the start date, and steps start with a dash',
      multiline: true,
      placeholder:
        'Day 1: Agree the goal\n- Write it with a number\n- Name one owner\nDay 5: Book the place',
    },
    {
      key: 'description',
      label: 'Description',
      multiline: true,
      placeholder: 'What this project is for, and when it is finished',
      optional: true,
    },
  ],
  categories: PROJECT_TEMPLATE_CATEGORIES,
  suggested: [
    CLIENT,
    date(START_KEY, 'Start date', '@today'),
    date(FINISH_KEY, 'Finish date', '@today'),
  ],
  blank: {
    payload: {
      name: '',
      client: '',
      description: '',
      budget: '',
      priority: '{{priority}}',
      finish: null,
      tasks: [],
    },
    variables: [priorityVariable()],
  },
  read: readProjectPayload,
  toText: (payload) => ({
    name: payload.name,
    client: payload.client,
    tasks: planToText(payload.tasks),
    description: payload.description,
  }),
  fromText: (text, base) => {
    const tasks = planFromText(text['tasks'] ?? '', base.tasks);
    return {
      ...base,
      name: (text['name'] ?? '').trim(),
      client: (text['client'] ?? '').trim(),
      description: (text['description'] ?? '').trim(),
      tasks,
      finish: movedFinish(base, tasks),
    };
  },
  problem: (payload) =>
    !payload.name
      ? 'Name the project first.'
      : payload.tasks.length === 0
        ? 'Add at least one task, such as “Day 1: Agree the goal”.'
        : null,
};

/** The variables a payload uses, described by the editor first and by its old self second. */
export function keptVariables(
  payload: unknown,
  edited: readonly TemplateVariable[],
  before: readonly TemplateVariable[] = [],
): readonly TemplateVariable[] {
  const known = new Set(edited.map((variable) => variable.key));
  return templateVariables({
    payload,
    variables: [...edited, ...before.filter((variable) => !known.has(variable.key))],
  });
}
