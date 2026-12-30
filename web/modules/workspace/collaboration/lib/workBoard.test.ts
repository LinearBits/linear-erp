import { describe, expect, it } from 'vitest';
import { dayShortLabel, setCompanyTimeZone } from '@erp/kit/days';
import { boardStats, compareTasks, dueInfo, taskBoardFilter, taskMovePatch } from './workBoard';

const now = new Date(2026, 10, 28, 12);
const at = (d: number, h = 12) => new Date(2026, 10, d, h).toISOString();

describe('work board', () => {
  it('filters to the board statuses, and to a project when one is picked', () => {
    expect(taskBoardFilter('')).toEqual({
      status: { $in: ['todo', 'in_progress', 'review', 'completed'] },
      parent_task_id: null,
    });
    expect(taskBoardFilter('p1')).toMatchObject({
      linked_entity_type: 'Project',
      linked_entity_id: 'p1',
    });
  });

  it('dates completion with the move', () => {
    expect(taskMovePatch('completed', now)).toEqual({
      status: 'completed',
      completed_date: now.toISOString(),
    });
    expect(taskMovePatch('review', now)).toEqual({ status: 'review', completed_date: null });
  });

  it('describes due dates', () => {
    expect(dueInfo({ status: 'todo', due_at: at(25) }, now)).toEqual({
      label: 'Overdue 3 d',
      tone: 'bad',
    });
    expect(dueInfo({ status: 'todo', due_at: at(28, 18) }, now)).toEqual({
      label: 'Due today',
      tone: 'warn',
    });
    expect(dueInfo({ status: 'todo', due_at: at(28, 9) }, now)?.tone).toBe('bad');
    expect(dueInfo({ status: 'todo', due_at: at(29) }, now)?.label).toBe('Due tomorrow');
    expect(dueInfo({ status: 'todo', due_at: at(30) }, now)).toEqual({
      label: `Due ${dayShortLabel('2026-11-30')}`,
      tone: 'neutral',
    });
    expect(dueInfo({ status: 'todo', due_at: at(30) }, now)?.label).not.toMatch(/2026/);
    expect(dueInfo({ status: 'completed', due_at: at(1) }, now)).toBeNull();
    expect(dueInfo({ status: 'todo' }, now)).toBeNull();
  });

  it('counts the board', () => {
    expect(
      boardStats(
        [
          { status: 'todo', priority: 'urgent', due_at: at(20) },
          { status: 'in_progress', priority: 'low' },
          { status: 'review', priority: 'high' },
          { status: 'completed', priority: 'urgent', due_at: at(1) },
        ],
        now,
      ),
    ).toEqual({ open: 3, inProgress: 1, review: 1, completed: 1, overdue: 1, urgent: 2 });
  });

  it('uses the company calendar for timestamps and keeps date-only deadlines open until day end', () => {
    setCompanyTimeZone('Asia/Tokyo');
    try {
      const now = new Date('2026-11-28T16:00:00Z');
      expect(dueInfo({ status: 'todo', due_at: '2026-11-29' }, now)).toEqual({
        label: 'Due today',
        tone: 'warn',
      });
      expect(dueInfo({ status: 'todo', due_at: '2026-11-28T14:00:00Z' }, now)).toEqual({
        label: 'Overdue 1 d',
        tone: 'bad',
      });
      expect(dueInfo({ status: 'todo', due_at: '2026-11-29T15:00:00Z' }, now)?.label).toBe(
        'Due tomorrow',
      );
    } finally {
      setCompanyTimeZone(undefined);
    }
  });

  it('orders urgent and soon-due work first', () => {
    const tasks = [
      { id: 'a', priority: 'low', due_at: at(29) },
      { id: 'b', priority: 'urgent' },
      { id: 'c', priority: 'medium', due_at: at(30) },
      { id: 'd', priority: 'medium', due_at: at(29) },
      { id: 'e', priority: 'medium' },
    ];
    expect([...tasks].sort(compareTasks).map((t) => t.id)).toEqual(['b', 'd', 'c', 'e', 'a']);
  });
});
