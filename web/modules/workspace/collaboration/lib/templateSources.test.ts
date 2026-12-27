import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { ErpRecord } from '@erp/kit/entity';

const getEntity = vi.fn();
const listEntities = vi.fn();
vi.mock('@erp-platform/api/client', () => ({
  getEntity: (...args: unknown[]) => getEntity(...args) as unknown,
  listEntities: (...args: unknown[]) => listEntities(...args) as unknown,
}));

import { loadProjectSource, projectSource, taskSource } from './templateSources';

const PROJECT = {
  id: 'p1',
  name: 'Northwind website',
  client_name: 'Northwind Trading',
  start_date: '2026-03-01',
  end_date: '2026-03-31',
  priority: 'high',
  budget: 9000,
};
const TASKS: readonly ErpRecord[] = [
  { id: 't2', title: 'Launch', due_at: '2026-03-31T17:00:00', priority: 'urgent' },
  { id: 't1', title: 'Collect the text', due_at: '2026-03-04T17:00:00', estimated_hours: 3 },
  { id: 't3', title: 'Someday' },
];

describe('taskSource', () => {
  it('keeps the work and turns the dates into a wait', () => {
    const { initial, known } = taskSource(
      {
        title: 'Call Northwind',
        created_at: '2026-03-01T12:00:00',
        due_at: '2026-03-06T17:00:00',
        priority: 'high',
        assigned_to_name: 'Sam Lee',
        linked_entity_name: 'Northwind Trading',
        linked_entity_type: 'Customer',
      },
      [
        { id: 's1', title: 'Find the number' },
        { id: 's2', title: '' },
      ],
    );
    expect(initial.payload.checklist).toEqual(['Find the number']);
    expect(initial.variables?.find((item) => item.key === 'due_date')?.defaultValue).toBe(
      '@today+5d',
    );
    expect(initial.variables?.find((item) => item.key === 'priority')?.defaultValue).toBe('high');
    expect(known).toEqual({ client: 'Northwind Trading', person: 'Sam Lee' });
  });
});

describe('projectSource', () => {
  it('turns due dates into days of the plan, and leaves the client and budget behind', () => {
    const { initial, known } = projectSource(PROJECT, TASKS, [
      { id: 's1', title: 'Ask for the logo', parent_task_id: 't1' },
    ]);
    expect(initial.payload.tasks.map((task) => [task.title, task.day])).toEqual([
      ['Collect the text', 3],
      ['Launch', 30],
      ['Someday', null],
    ]);
    expect(initial.payload.tasks[0]?.checklist).toEqual(['Ask for the logo']);
    expect(initial.payload.finish).toEqual({ label: 'Finish date', day: 30 });
    expect(initial.payload.client).toBe('{{client}}');
    expect(initial.payload.budget).toBe('');
    expect(known).toEqual({ client: 'Northwind Trading' });
  });

  it('counts from the first due date when the project has no start', () => {
    const { initial } = projectSource({ ...PROJECT, start_date: null }, TASKS, []);
    expect(initial.payload.tasks[0]?.day).toBe(0);
  });
});

describe('loadProjectSource', () => {
  beforeEach(() => {
    getEntity.mockReset().mockResolvedValue(PROJECT);
    listEntities.mockReset();
  });

  it('reads the tasks, then their steps, and says when there are too many', async () => {
    listEntities.mockImplementation(
      (_entity: string, params: { filter: ErpRecord; page: number }) =>
        Promise.resolve(
          params.filter['linked_entity_id']
            ? params.page === 1
              ? { items: TASKS, total: 7 }
              : { items: [], total: 7 }
            : { items: [{ id: 's1', title: 'Step', parent_task_id: 't2' }], total: 1 },
        ),
    );
    const source = await loadProjectSource('p1');
    expect(listEntities.mock.calls[0]?.[1]).toMatchObject({
      filter: { linked_entity_type: 'Project', linked_entity_id: 'p1', parent_task_id: null },
    });
    expect(listEntities.mock.calls.at(-1)?.[1]).toMatchObject({
      filter: { parent_task_id: { $in: ['t2', 't1', 't3'] } },
    });
    expect(source.note).toBe('The first 3 of 7 tasks are included.');
    expect(source.initial.payload.tasks.at(1)?.checklist).toEqual(['Step']);
  });
});
