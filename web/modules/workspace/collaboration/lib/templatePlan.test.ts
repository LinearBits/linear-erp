import { describe, expect, it } from 'vitest';
import { renderTemplatePayload } from '@linearbits/shared/templates';
import { localDayOf } from '@erp/kit/days';
import { PROJECT_TEMPLATES } from './projectTemplates';
import { withoutGaps } from './templateFill';
import type { ProjectTemplatePayload } from './templatePayloads';
import {
  amountOf,
  dueInstant,
  finishDayOf,
  planLength,
  projectRunStep,
  startForFinish,
  taskRunStep,
} from './templatePlan';

const PLAN: ProjectTemplatePayload = {
  name: 'Open  the shop',
  client: '',
  description: 'Why\n\n\n\nHow',
  budget: '1,200.50',
  priority: 'high',
  finish: { label: 'Opening day', day: 10 },
  tasks: [
    {
      title: 'Sign',
      description: '',
      checklist: ['Read it', ' '],
      day: 0,
      priority: 'high',
      hours: 2,
    },
    { title: 'Paint', description: '', checklist: [], day: 4, priority: 'low', hours: null },
    { title: 'Tidy', description: '', checklist: [], day: 14, priority: 'low', hours: null },
    { title: 'Think', description: '', checklist: [], day: null, priority: 'medium', hours: null },
  ],
};
const dueDays = (start: string, skipped?: ReadonlySet<number>) =>
  (projectRunStep(PLAN, { start, skipped }).children ?? []).map((step) =>
    localDayOf(step.record['due_at']),
  );

describe('the dates of a plan', () => {
  it('move with the start date', () => {
    expect(dueDays('2026-03-01')).toEqual(['2026-03-01', '2026-03-05', '2026-03-15', null]);
    expect(dueDays('2026-03-08')).toEqual(['2026-03-08', '2026-03-12', '2026-03-22', null]);
  });

  it('are worked back from the finish', () => {
    expect(startForFinish(PLAN, '2027-01-05')).toBe('2026-12-26');
    expect(finishDayOf(PLAN, '2026-12-26')).toBe('2027-01-05');
    expect(startForFinish({ ...PLAN, finish: null }, '2027-01-05')).toBe('2027-01-05');
  });

  it('cover the last task that is kept', () => {
    expect(planLength(PLAN)).toBe(14);
    expect(planLength(PLAN, new Set([2]))).toBe(10);
    expect(projectRunStep(PLAN, { start: '2026-03-01' }).record).toMatchObject({
      start_date: '2026-03-01',
      end_date: '2026-03-15',
    });
  });

  it('put the ready plans on real days', () => {
    for (const template of PROJECT_TEMPLATES) {
      const payload = renderTemplatePayload(template.payload, {}, {});
      const root = projectRunStep(payload, { start: '2026-02-20' });
      expect(root.children).toHaveLength(payload.tasks.length);
      for (const [index, step] of (root.children ?? []).entries()) {
        const { day } = payload.tasks[index] ?? {};
        if (typeof day === 'number') expect(step.record['due_at'], step.label).toBeTruthy();
      }
    }
  });
});

describe('dueInstant', () => {
  it('keeps the day and the clock time asked for', () => {
    const at = new Date(dueInstant('2026-06-10', '09:30') ?? '');
    expect([at.getHours(), at.getMinutes()]).toEqual([9, 30]);
    expect(new Date(dueInstant('2026-06-10') ?? '').getHours()).toBe(17);
  });

  it('has no instant without a day', () => {
    expect(dueInstant('')).toBeNull();
    expect(dueInstant('[[Due date]]')).toBeNull();
  });
});

describe('the records', () => {
  it('tidy the words and leave out what is empty', () => {
    const root = projectRunStep(PLAN, { start: '2026-03-01', skipped: new Set([1, 2, 3]) });
    expect(root.record).toMatchObject({
      name: 'Open the shop',
      budget: 1200.5,
      status: 'planning',
      priority: 'high',
      description: 'Why\n\nHow',
    });
    expect(root.record).not.toHaveProperty('client_name');
    expect(root.children).toHaveLength(1);
    expect(root.children?.[0]?.children?.map((step) => step.label)).toEqual(['Read it']);
    expect(root.link?.('p1')).toEqual({ linked_entity_type: 'Project', linked_entity_id: 'p1' });
  });

  it('put a task on its project, with its assignee and template', () => {
    const step = taskRunStep(
      {
        title: 'Call',
        description: '',
        checklist: [],
        priority: 'nonsense',
        due: '2026-06-10',
        time: '',
        hours: 1,
      },
      {
        checklist: ['One', '', 'Two', 'Call [[Client]]'],
        project: { id: 'p1', name: 'Launch' },
        assignee: 'u1',
        templateId: 't1',
      },
    );
    expect(step.record).toMatchObject({
      title: 'Call',
      linked_entity_type: 'Project',
      linked_entity_id: 'p1',
      assigned_to: 'u1',
      template_id: 't1',
      priority: 'medium',
      estimated_hours: 1,
    });
    expect(step.children?.map((child) => child.record)).toEqual([
      { title: 'One', status: 'todo' },
      { title: 'Two', status: 'todo' },
    ]);
  });

  it('read an amount only when it is one', () => {
    expect(amountOf('1,200')).toBe(1200);
    expect(amountOf('')).toBeNull();
    expect(amountOf('[[Budget]]')).toBeNull();
    expect(amountOf('-5')).toBeNull();
  });
});

describe('withoutGaps', () => {
  it('drops only the lines and sentences whose blank stayed empty', () => {
    expect(
      withoutGaps('Client: Northwind\nOrder: [[Order number]]\n\nCall first. Ask for [[Name]].'),
    ).toBe('Client: Northwind\n\nCall first.');
    expect(withoutGaps('Nothing missing.')).toBe('Nothing missing.');
  });
});
