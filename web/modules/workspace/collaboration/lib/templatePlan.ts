import type { ErpRecord } from '@erp/kit/entity';
import { addDays, isIsoDay, localDayStart, localHourOf } from '@erp/kit/days';
import { projectTaskDraft } from './projectDetail';
import {
  asPriority,
  type ProjectTemplatePayload,
  type TaskTemplatePayload,
} from './templatePayloads';
import type { RunStep } from './templateRun';
import { withoutGaps } from './templateFill';

/** A filled-in template turned into dates and into the records to create. */

const END_OF_WORK_MINUTES = 17 * 60;
const HOUR_MS = 3_600_000;

/** The instant a task is due: that clock time in the company's zone, or the end of its working day. */
export function dueInstant(day: string, time = ''): string | null {
  if (!isIsoDay(day)) return null;
  const clock = /^(\d{1,2}):(\d{2})/.exec(time.trim());
  const minutes = clock ? Number(clock[1]) * 60 + Number(clock[2]) : END_OF_WORK_MINUTES;
  const at = Date.parse(localDayStart(day)) + minutes * 60_000;
  // The clocks change on a few days of the year: the hour meant is the one on the wall.
  const shift = Math.floor(minutes / 60) - localHourOf(new Date(at)).hour;
  return new Date(at + (Math.abs(shift) === 1 ? shift * HOUR_MS : 0)).toISOString();
}

export function planDay(start: string, day: number | null): string | null {
  return day === null || !isIsoDay(start) ? null : addDays(start, day);
}

/** The start that puts the finish on `finish`. */
export function startForFinish(payload: ProjectTemplatePayload, finish: string): string {
  return payload.finish && isIsoDay(finish) ? addDays(finish, -payload.finish.day) : finish;
}

export function finishDayOf(payload: ProjectTemplatePayload, start: string): string {
  return payload.finish ? (planDay(start, payload.finish.day) ?? '') : '';
}

/** How many days the plan covers: the finish or the last task, whichever is later. */
export function planLength(
  payload: ProjectTemplatePayload,
  skipped: ReadonlySet<number> = new Set(),
): number {
  return Math.max(
    0,
    payload.finish?.day ?? 0,
    ...payload.tasks.map((task, index) => (skipped.has(index) ? 0 : (task.day ?? 0))),
  );
}

/** A plain amount, or null for anything a money field cannot hold. */
export function amountOf(value: string): number | null {
  const amount = Number(value.replace(/[\s,]/g, ''));
  return value.trim() && Number.isFinite(amount) && amount >= 0 ? amount : null;
}

/** What is left of a checklist once optional parts dropped out. */
export function checklistItems(checklist: readonly string[]): readonly string[] {
  return checklist.map((item) => withoutGaps(item).replace(/\s+/g, ' ')).filter(Boolean);
}

function checklistSteps(prefix: string, items: readonly string[]): readonly RunStep[] {
  return checklistItems(items).map((title, index) => ({
    id: `${prefix}.${index}`,
    label: title,
    entity: 'Task',
    record: { title, status: 'todo' },
  }));
}

const asParent = (id: string) => ({ parent_task_id: id });

/** The task and its steps, from a payload whose blanks are filled in. */
export function taskRunStep(
  payload: TaskTemplatePayload,
  options: {
    readonly checklist: readonly string[];
    readonly project?: ErpRecord | null | undefined;
    readonly assignee?: string | undefined;
    readonly templateId?: string | undefined;
  },
): RunStep {
  const title = payload.title.replace(/\s+/g, ' ').trim();
  const priority = asPriority(payload.priority);
  const description = withoutGaps(payload.description);
  const due = dueInstant(payload.due.trim(), payload.time);
  return {
    id: 'task',
    label: title,
    entity: 'Task',
    record: {
      ...(options.project
        ? projectTaskDraft(options.project, title, priority)
        : { title, status: 'todo', priority, progress: 0 }),
      ...(description ? { description } : {}),
      ...(due ? { due_at: due } : {}),
      ...(payload.hours !== null ? { estimated_hours: payload.hours } : {}),
      ...(options.assignee ? { assigned_to: options.assignee } : {}),
      ...(options.templateId ? { template_id: options.templateId } : {}),
    },
    link: asParent,
    children: checklistSteps('task', options.checklist),
  };
}

/** The project, its tasks with their dates, and each task's steps. */
export function projectRunStep(
  payload: ProjectTemplatePayload,
  options: { readonly start: string; readonly skipped?: ReadonlySet<number> | undefined },
): RunStep {
  const { start, skipped = new Set<number>() } = options;
  const name = payload.name.replace(/\s+/g, ' ').trim();
  const description = withoutGaps(payload.description);
  const budget = amountOf(payload.budget);
  const client = withoutGaps(payload.client);
  return {
    id: 'project',
    label: name,
    entity: 'Project',
    record: {
      name,
      status: 'planning',
      progress: 0,
      priority: asPriority(payload.priority),
      start_date: start,
      end_date: addDays(start, planLength(payload, skipped)),
      ...(client ? { client_name: client } : {}),
      ...(description ? { description } : {}),
      ...(budget !== null ? { budget } : {}),
    },
    link: (id) => ({ linked_entity_type: 'Project', linked_entity_id: id }),
    children: payload.tasks.flatMap((task, index): RunStep[] => {
      if (skipped.has(index)) return [];
      const title = task.title.replace(/\s+/g, ' ').trim();
      const day = planDay(start, task.day);
      const due = day ? dueInstant(day) : null;
      const text = withoutGaps(task.description);
      return [
        {
          id: `project.${index}`,
          label: title,
          entity: 'Task',
          record: {
            title,
            status: 'todo',
            priority: task.priority,
            progress: 0,
            linked_entity_name: name,
            ...(text ? { description: text } : {}),
            ...(due ? { due_at: due } : {}),
            ...(task.hours !== null ? { estimated_hours: task.hours } : {}),
          },
          link: asParent,
          children: checklistSteps(`project.${index}`, task.checklist),
        },
      ];
    }),
  };
}
