import type { TemplateDefinition, TemplateVariable } from '@linearbits/shared/templates';
import { PRIORITY_OPTIONS } from './tasks';

export type TaskPriority = (typeof PRIORITY_OPTIONS)[number]['value'];

/** One task to make. Every text may hold `{{variables}}`. */
export interface TaskTemplatePayload {
  readonly title: string;
  readonly description: string;
  /** Each becomes a subtask, in this order. */
  readonly checklist: readonly string[];
  readonly priority: string;
  /** The due day as `2026-12-31`, usually {@link dayTag} of a variable; '' for none. */
  readonly due: string;
  /** The clock time on that day, a {@link rawTag}; '' for the end of the working day. */
  readonly time: string;
  readonly hours: number | null;
}

export interface ProjectTemplateTask {
  readonly title: string;
  readonly description: string;
  readonly checklist: readonly string[];
  /** Days after the start date; null for a task with no due date. */
  readonly day: number | null;
  readonly priority: TaskPriority;
  readonly hours: number | null;
}

export interface ProjectTemplatePayload {
  readonly name: string;
  readonly client: string;
  readonly description: string;
  readonly budget: string;
  readonly priority: string;
  /** The day the plan works toward ("Opening day"), counted from the start; null when it has none. */
  readonly finish: { readonly label: string; readonly day: number } | null;
  readonly tasks: readonly ProjectTemplateTask[];
}

export type TaskTemplate = TemplateDefinition<TaskTemplatePayload>;
export type ProjectTemplate = TemplateDefinition<ProjectTemplatePayload>;

/** Filled from the dates at the top of the project form, never asked for as a field. */
export const START_KEY = 'start_date';
export const FINISH_KEY = 'finish_date';

export const DUE_VARIABLE: TemplateVariable = {
  key: 'due_date',
  label: 'Due date',
  type: 'date',
  defaultValue: '@today+3b',
  group: 'Schedule',
};

/** A date as the server reads it, not as a sentence does. */
export const dayTag = (key: string): string => `{{${key} | date:"iso"}}`;
/** An answer exactly as it was typed. */
export const rawTag = (key: string): string => `{{${key} | trim}}`;

export function priorityVariable(defaultValue: TaskPriority = 'medium'): TemplateVariable {
  return {
    key: 'priority',
    label: 'Priority',
    type: 'choice',
    options: PRIORITY_OPTIONS.map(({ value, label }) => ({ value, label })),
    defaultValue,
    group: 'Schedule',
  };
}

const asText = (value: unknown): string => (typeof value === 'string' ? value : '');

const asList = (value: unknown): readonly string[] =>
  Array.isArray(value)
    ? value.filter((item): item is string => typeof item === 'string' && item.trim() !== '')
    : [];

const asRecord = (value: unknown): Readonly<Record<string, unknown>> =>
  typeof value === 'object' && value !== null && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : {};

export function asHours(value: unknown): number | null {
  const hours = typeof value === 'string' ? Number(value) : value;
  return typeof hours === 'number' && Number.isFinite(hours) && hours > 0 ? hours : null;
}

const asDay = (value: unknown): number | null =>
  typeof value === 'number' && Number.isFinite(value) ? Math.round(value) : null;

/** A stored priority, or medium for anything else. */
export function asPriority(value: unknown): TaskPriority {
  const text = asText(value).trim().toLowerCase();
  return PRIORITY_OPTIONS.find((option) => option.value === text)?.value ?? 'medium';
}

/** A saved payload may come from an older version or another device: keep what fits. */
export function readTaskPayload(value: unknown): TaskTemplatePayload {
  const payload = asRecord(value);
  return {
    title: asText(payload['title']),
    description: asText(payload['description']),
    checklist: asList(payload['checklist']),
    priority: asText(payload['priority']) || 'medium',
    due: asText(payload['due']),
    time: asText(payload['time']),
    hours: asHours(payload['hours']),
  };
}

export function readProjectPayload(value: unknown): ProjectTemplatePayload {
  const payload = asRecord(value);
  const finish = asRecord(payload['finish']);
  const finishDay = asDay(finish['day']);
  const tasks = Array.isArray(payload['tasks']) ? payload['tasks'] : [];
  return {
    name: asText(payload['name']),
    client: asText(payload['client']),
    description: asText(payload['description']),
    budget: asText(payload['budget']),
    priority: asText(payload['priority']) || 'medium',
    finish:
      finishDay !== null && finishDay > 0
        ? { label: asText(finish['label']) || 'Finish date', day: finishDay }
        : null,
    tasks: tasks.flatMap((item): ProjectTemplateTask[] => {
      const task = asRecord(item);
      const title = asText(task['title']);
      if (!title.trim()) return [];
      return [
        {
          title,
          description: asText(task['description']),
          checklist: asList(task['checklist']),
          day: asDay(task['day']),
          priority: asPriority(task['priority']),
          hours: asHours(task['hours']),
        },
      ];
    }),
  };
}

/** Text left after optional parts dropped out, without the gaps they leave. */
export function tidyText(text: string): string {
  return text
    .replace(/[ \t]+$/gm, '')
    .replace(/\n{3,}/g, '\n\n')
    .trim();
}
