import { describe, expect, it } from 'vitest';
import {
  assigneeColumns,
  assigneeMovePatch,
  assigneeOf,
  projectProgress,
  projectTaskDraft,
  projectTimeline,
  UNASSIGNED,
} from './projectDetail';
import { dayBucket, groupNotifications, isNotificationGrouping } from './notificationGroups';
import { NOTIFICATION_FIELDS } from '../notifications';

const now = new Date('2026-11-28T12:00:00');

describe('project progress', () => {
  it('counts tasks by stage, done share and overdue open work', () => {
    const progress = projectProgress(
      [
        { status: 'todo', due_at: '2026-11-20T09:00:00', estimated_hours: 4 },
        { status: 'in_progress', estimated_hours: 2, actual_hours: 1.5 },
        { status: 'completed', due_at: '2026-11-01T09:00:00', estimated_hours: 6, actual_hours: 7 },
        { status: 'review', estimated_hours: '0' },
      ],
      now,
    );
    expect(progress.byStatus).toEqual({ todo: 1, in_progress: 1, review: 1, completed: 1 });
    expect(progress).toMatchObject({ total: 4, done: 1, open: 3, overdue: 1, percent: 25 });
    // One task has no estimate, so hours progress is left out.
    expect(progress.hoursPercent).toBeNull();
    expect(progress.estimatedHours).toBe(12);
    expect(progress.actualHours).toBe(8.5);
  });

  it('weighs by hours when every task is estimated, and is empty without tasks', () => {
    const progress = projectProgress(
      [
        { status: 'completed', estimated_hours: 6 },
        { status: 'todo', estimated_hours: 2 },
      ],
      now,
    );
    expect(progress.percent).toBe(50);
    expect(progress.hoursPercent).toBe(75);
    expect(projectProgress([], now).percent).toBeNull();
  });
});

describe('project timeline', () => {
  const project = (start: string, end: string, status = 'active') => ({
    start_date: start,
    end_date: end,
    status,
  });

  it('says how far into the plan today falls', () => {
    expect(projectTimeline(project('2026-11-01', '2026-12-01'), '2026-11-16')).toEqual({
      elapsedPercent: 50,
      label: '15 days left',
      tone: 'neutral',
    });
    expect(projectTimeline(project('2026-11-01', '2026-12-01'), '2026-11-28').tone).toBe('warn');
    expect(projectTimeline(project('2026-11-01', '2026-11-28'), '2026-11-28').label).toBe(
      'Ends today',
    );
    expect(projectTimeline(project('2026-11-01', '2026-11-27'), '2026-11-28')).toMatchObject({
      label: '1 day past the end',
      tone: 'bad',
    });
  });

  it('handles not started, open-ended, completed and cancelled projects', () => {
    expect(projectTimeline(project('2026-12-01', '2026-12-31'), '2026-11-28').label).toBe(
      'Starts in 3 days',
    );
    expect(projectTimeline(project('2026-11-01', ''), '2026-11-28').label).toBe('No end date');
    expect(
      projectTimeline(project('2026-11-01', '2026-11-02', 'completed'), '2026-11-28').tone,
    ).toBe('good');
    expect(
      projectTimeline(project('2026-11-01', '2026-11-02', 'cancelled'), '2026-11-28')
        .elapsedPercent,
    ).toBeNull();
  });

  it('links a new task to the project', () => {
    expect(projectTaskDraft({ id: 'p1', name: 'Shop fit' }, '  Order shelves ', 'high')).toEqual({
      title: 'Order shelves',
      status: 'todo',
      priority: 'high',
      progress: 0,
      linked_entity_type: 'Project',
      linked_entity_id: 'p1',
      linked_entity_name: 'Shop fit',
    });
  });
});

describe('board by assignee', () => {
  const tasks = [
    { assigned_to: 'u1', assigned_to_name: 'Amira', status: 'todo' },
    { assigned_to: 'u2', assigned_to_name: 'Omar', status: 'todo' },
    { assigned_to: 'u2', assigned_to_name: 'Omar', status: 'in_progress' },
    { assigned_to: 'u1', assigned_to_name: 'Amira', status: 'completed' },
    { status: 'todo' },
  ];

  it('puts unassigned work first, then the busiest people', () => {
    expect(assigneeColumns(tasks)).toEqual([
      { id: UNASSIGNED, title: 'Unassigned', open: 1 },
      { id: 'u2', title: 'Omar', open: 2 },
      { id: 'u1', title: 'Amira', open: 1 },
    ]);
    expect(assigneeOf(tasks[4]!)).toBe(UNASSIGNED);
  });

  it('reassigns, or clears the assignee', () => {
    expect(assigneeMovePatch('u1', 'Amira')).toEqual({
      assigned_to: 'u1',
      assigned_to_name: 'Amira',
    });
    expect(assigneeMovePatch(UNASSIGNED, 'Unassigned')).toEqual({
      assigned_to: null,
      assigned_to_name: null,
    });
  });
});

describe('notification groups', () => {
  const n = (id: string, created: string, extra: Record<string, unknown> = {}) => ({
    id,
    created_at: created,
    is_read: false,
    ...extra,
  });

  it('buckets by day', () => {
    expect(dayBucket('2026-11-28T08:00:00', now).title).toBe('Today');
    expect(dayBucket('2026-11-27T23:00:00', now).title).toBe('Yesterday');
    expect(dayBucket('nope', now).key).toBe('undated');
    expect(dayBucket('2026-10-01T08:00:00', now).title).toMatch(/2026/);
    const monday = new Date('2026-11-23T08:00:00');
    expect(dayBucket(monday.toISOString(), now).title).toBe(
      new Intl.DateTimeFormat(undefined, { weekday: 'long' }).format(monday),
    );
  });

  it('groups by day in arrival order with unread ids', () => {
    const groups = groupNotifications(
      [
        n('a', '2026-11-28T10:00:00'),
        n('b', '2026-11-28T09:00:00', { is_read: true }),
        n('c', '2026-11-27T09:00:00'),
      ],
      'day',
      now,
    );
    expect(groups.map((g) => [g.title, g.items.length, g.unread])).toEqual([
      ['Today', 2, 1],
      ['Yesterday', 1, 1],
    ]);
    expect(groups[0]!.unreadIds).toEqual(['a']);
  });

  it('asks the server for the record id that tells records apart', () => {
    expect(NOTIFICATION_FIELDS).toContain('entity_id');
  });

  it('groups by record with who sent them, and by kind', () => {
    const rows = [
      n('a', '2026-11-28T10:00:00', {
        entity_type: 'purchase_order',
        entity_id: 'po1',
        entity_name: 'PO-0042',
        actor_name: 'Amira',
        type: 'approval',
      }),
      n('b', '2026-11-28T09:00:00', {
        entity_type: 'purchase_order',
        entity_id: 'po1',
        actor_name: 'Omar',
        type: 'comment',
      }),
      n('c', '2026-11-28T08:00:00', { type: 'approval' }),
    ];
    const byRecord = groupNotifications(rows, 'record', now);
    expect(byRecord.map((g) => [g.title, g.detail, g.items.length])).toEqual([
      ['PO-0042', 'Purchase order · from Amira and 1 more', 2],
      ['General', 'Not about a record', 1],
    ]);
    const byKind = groupNotifications(rows, 'type', now);
    expect(byKind.map((g) => [g.title, g.items.length])).toEqual([
      ['Approval', 2],
      ['Comment', 1],
    ]);
    expect(groupNotifications(rows, 'none', now)).toHaveLength(1);
    expect(isNotificationGrouping('record')).toBe(true);
    expect(isNotificationGrouping('weekly')).toBe(false);
  });
});
