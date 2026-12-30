import { describe, expect, it } from 'vitest';
import { dueFirst, inQueueView, queueTotals, queueView } from './queue';
import { priorityQueue } from './sla';

const now = Date.parse('2026-11-28T12:00:00Z');
const hoursAgo = (h: number) => new Date(now - h * 3_600_000).toISOString();

const lanes = priorityQueue(
  [
    { id: 'a', status: 'open', priority: 'urgent', opened_at: hoursAgo(6) },
    {
      id: 'b',
      status: 'pending',
      priority: 'urgent',
      opened_at: hoursAgo(3.5),
      assigned_to_id: 'u1',
    },
    { id: 'c', status: 'open', priority: 'low', opened_at: hoursAgo(1), assigned_to_id: 'u2' },
    { id: 'd', status: 'resolved', priority: 'low', opened_at: hoursAgo(9) },
  ],
  now,
);

describe('support queue views', () => {
  it('reads the view from the URL, all by default', () => {
    expect(queueView('breached')).toBe('breached');
    expect(queueView('unassigned')).toBe('unassigned');
    expect(queueView('nonsense')).toBe('all');
    expect(queueView(null)).toBe('all');
  });

  it('keeps the items of a view', () => {
    const items = lanes.flatMap((lane) => lane.items);
    const ids = (view: Parameters<typeof inQueueView>[1]) =>
      items.filter((item) => inQueueView(item, view)).map((item) => item.record.id);
    expect(ids('all')).toEqual(['a', 'b', 'c']);
    expect(ids('breached')).toEqual(['a']);
    expect(ids('due_soon')).toEqual(['b']);
    expect(ids('unassigned')).toEqual(['a']);
  });

  it('lists every lane in one queue, the most overdue first', () => {
    expect(dueFirst(lanes, 'all').map((item) => item.record.id)).toEqual(['a', 'b', 'c']);
    expect(dueFirst(lanes, 'unassigned').map((item) => item.record.id)).toEqual(['a']);
  });

  it('puts work due soon in a lower lane ahead of work on track in a higher one', () => {
    const mixed = priorityQueue(
      [
        { id: 'urgent-fresh', status: 'open', priority: 'urgent', opened_at: hoursAgo(0.5) },
        { id: 'low-late', status: 'open', priority: 'low', opened_at: hoursAgo(119) },
      ],
      now,
    );
    expect(dueFirst(mixed, 'all').map((item) => item.record.id)).toEqual([
      'low-late',
      'urgent-fresh',
    ]);
  });

  it('totals the open work across lanes', () => {
    expect(queueTotals(lanes)).toEqual({ open: 3, breached: 1, dueSoon: 1, unassigned: 1 });
  });
});
