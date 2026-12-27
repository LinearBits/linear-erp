import type { TemplateVariable } from '@linearbits/shared/templates';
import {
  dayTag,
  DUE_VARIABLE,
  priorityVariable,
  rawTag,
  type ProjectTemplate,
  type ProjectTemplateTask,
  type TaskPriority,
  type TaskTemplate,
} from './templatePayloads';

/** The shapes the ready templates are written in, and the fields they share. */

export const TASK_TEMPLATE_CATEGORIES = [
  { id: 'meeting', label: 'Meetings' },
  { id: 'sales', label: 'Sales' },
  { id: 'support', label: 'Customer care' },
  { id: 'finance', label: 'Finance' },
  { id: 'hr', label: 'People' },
  { id: 'inventory', label: 'Stock' },
  { id: 'purchasing', label: 'Purchasing' },
  { id: 'operations', label: 'Operations' },
  { id: 'marketing', label: 'Marketing' },
  { id: 'it', label: 'IT' },
  { id: 'product', label: 'Product and design' },
  { id: 'general', label: 'Other' },
] as const;

export type TaskTemplateCategory = (typeof TASK_TEMPLATE_CATEGORIES)[number]['id'];

type More = Partial<Omit<TemplateVariable, 'key' | 'label' | 'type' | 'placeholder'>>;

const field =
  (type: NonNullable<TemplateVariable['type']>) =>
  (key: string, label: string, placeholder: string, more: More = {}): TemplateVariable => ({
    key,
    label,
    type,
    placeholder,
    ...more,
  });

export const text = field('text');
export const long = field('longText');
export const money = field('money');
export const number = field('number');
export const url = field('url');

export const date = (
  key: string,
  label: string,
  defaultValue: string,
  more: More = {},
): TemplateVariable => ({ key, label, type: 'date', defaultValue, group: 'Schedule', ...more });

export const time = (key: string, label: string, more: More = {}): TemplateVariable => ({
  key,
  label,
  type: 'time',
  group: 'Schedule',
  ...more,
});

/** A field with a fixed set of answers and no answer picked for the person. */
export const choice = (
  key: string,
  label: string,
  options: readonly string[],
  more: More = {},
): TemplateVariable => ({
  key,
  label,
  type: 'choice',
  options: options.map((value) => ({ value })),
  ...more,
});

export const optional = { optional: true } as const;

export const CLIENT = text('client', 'Client', 'Northwind Trading', {
  sources: ['client_name', 'customer'],
});

export interface TaskTemplateSpec {
  /** Also the id of its row in `erp.task_templates`, so the two are one template. */
  readonly id: string;
  readonly name: string;
  readonly category: TaskTemplateCategory;
  readonly when: string;
  readonly tags?: readonly string[];
  readonly title: string;
  readonly description: string;
  readonly checklist: readonly string[];
  readonly priority: TaskPriority;
  readonly hours: number;
  /** The variable that says when it is due; a due date in three working days when left out. */
  readonly due?: string;
  readonly time?: string;
  readonly dueIn?: string;
  readonly variables: readonly TemplateVariable[];
}

export function taskTemplate(spec: TaskTemplateSpec): TaskTemplate {
  return {
    id: spec.id,
    title: spec.name,
    category: spec.category,
    when: spec.when,
    ...(spec.tags ? { tags: spec.tags } : {}),
    payload: {
      title: spec.title,
      description: spec.description,
      checklist: spec.checklist,
      priority: '{{priority}}',
      due: dayTag(spec.due ?? DUE_VARIABLE.key),
      time: spec.time ? rawTag(spec.time) : '',
      hours: spec.hours,
    },
    variables: [
      ...spec.variables,
      ...(spec.due
        ? []
        : [spec.dueIn ? { ...DUE_VARIABLE, defaultValue: spec.dueIn } : DUE_VARIABLE]),
      priorityVariable(spec.priority),
    ],
  };
}

export const PROJECT_TEMPLATE_CATEGORIES = [
  { id: 'opening', label: 'Openings and moves' },
  { id: 'launch', label: 'Launches and events' },
  { id: 'control', label: 'Stock and finance' },
  { id: 'people', label: 'People and clients' },
] as const;

export interface ProjectTemplateSpec {
  readonly id: string;
  readonly name: string;
  readonly category: (typeof PROJECT_TEMPLATE_CATEGORIES)[number]['id'];
  readonly when: string;
  readonly title: string;
  readonly client?: string;
  readonly description: string;
  readonly budget?: boolean;
  readonly priority: TaskPriority;
  readonly finish: { readonly label: string; readonly day: number };
  readonly tasks: readonly ProjectTemplateTask[];
  readonly variables: readonly TemplateVariable[];
}

/** A task of a project plan: the days after the start, its name and its steps. */
export function step(
  day: number,
  title: string,
  checklist: readonly string[] = [],
  more: { readonly priority?: TaskPriority; readonly hours?: number } = {},
): ProjectTemplateTask {
  return {
    title,
    description: '',
    checklist,
    day,
    priority: more.priority ?? 'medium',
    hours: more.hours ?? null,
  };
}

const BUDGET = money('budget', 'Budget', '25,000', { optional: true });

export function projectTemplate(spec: ProjectTemplateSpec): ProjectTemplate {
  return {
    id: spec.id,
    title: spec.name,
    category: spec.category,
    when: spec.when,
    payload: {
      name: spec.title,
      client: spec.client ?? '',
      description: spec.description,
      budget: spec.budget ? rawTag('budget') : '',
      priority: '{{priority}}',
      finish: spec.finish,
      tasks: spec.tasks,
    },
    variables: [
      ...spec.variables,
      ...(spec.budget ? [BUDGET] : []),
      { ...priorityVariable(spec.priority), group: undefined },
    ],
  };
}
