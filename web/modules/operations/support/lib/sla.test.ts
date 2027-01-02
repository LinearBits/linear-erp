import { describe, expect, it } from 'vitest';
import {
  formatDuration,
  priorityOf,
  priorityQueue,
  resolutionClock,
  responseClock,
  slaClock,
  slaMetRate,
  slaTargetsFor,
} from './sla';
import { buildThread, firstReplyAt, threadStats } from './thread';

const H = 3_600_000;
const T0 = Date.parse('2026-11-28T08:00:00Z');

describe('service clocks', () => {
  it('formats durations compactly', () => {
    expect(formatDuration(45 * 60_000)).toBe('45 m');
    expect(formatDuration(3 * H + 10 * 60_000)).toBe('3 h 10 m');
    expect(formatDuration(5 * H)).toBe('5 h');
    expect(formatDuration(52 * H)).toBe('2 d 4 h');
    expect(formatDuration(-90 * 60_000)).toBe('1 h 30 m');
  });

  it('runs, warns, breaches, and stops met or missed', () => {
    expect(slaClock(T0, 4, null, T0 + H)).toMatchObject({ state: 'on_track', label: '3 h left' });
    expect(slaClock(T0, 4, null, T0 + 3.5 * H).state).toBe('due_soon');
    expect(slaClock(T0, 4, null, T0 + 6 * H)).toMatchObject({
      state: 'breached',
      label: 'Breached 2 h ago',
      used: 1.5,
    });
    expect(slaClock(T0, 4, T0 + 3 * H, T0 + 9 * H)).toMatchObject({
      state: 'met',
      label: 'Met in 3 h',
    });
    expect(slaClock(T0, 4, T0 + 5 * H, T0 + 9 * H)).toMatchObject({
      state: 'missed',
      label: 'Missed by 1 h',
    });
    expect(slaClock(null, 4, null, T0).state).toBe('unknown');
  });

  it('times resolution by priority and stops it when resolved', () => {
    const opened = '2026-11-28T08:00:00Z';
    expect(priorityOf({ priority: 'URGENT' })).toBe('urgent');
    expect(priorityOf({ priority: 'whatever' })).toBe('normal');
    const urgent = resolutionClock(
      { priority: 'urgent', status: 'open', opened_at: opened },
      T0 + 5 * H,
    );
    expect(urgent.state).toBe('breached');
    const done = resolutionClock(
      {
        priority: 'low',
        status: 'resolved',
        opened_at: opened,
        resolved_at: '2026-11-29T08:00:00Z',
      },
      T0 + 100 * H,
    );
    expect(done.state).toBe('met');
  });

  it('stops the reply clock at the first reply, or at resolution', () => {
    const ticket = { priority: 'high', status: 'open', created_at: '2026-11-28T08:00:00Z' };
    expect(responseClock(ticket, T0 + 2 * H, T0 + 10 * H).state).toBe('met');
    expect(responseClock(ticket, null, T0 + 5 * H).state).toBe('breached');
    expect(
      responseClock(
        { ...ticket, status: 'resolved', resolved_at: '2026-11-28T09:00:00Z' },
        null,
        T0 + 10 * H,
      ).state,
    ).toBe('met');
  });

  it('prefers stored raw_payload.sla_policy targets and deadlines over priority defaults', () => {
    const vipNormal = {
      priority: 'normal',
      status: 'open',
      opened_at: '2026-11-28T08:00:00Z',
      raw_payload: {
        sla_policy: {
          first_response_hours: 2,
          first_response_due_at: '2026-11-28T10:00:00Z',
          resolution_hours: 12,
          resolution_due_at: '2026-11-28T20:00:00Z',
          escalation_role: 'supervisor',
        },
      },
    };
    expect(slaTargetsFor(vipNormal)).toMatchObject({
      respond: 2,
      resolve: 12,
      escalationRole: 'supervisor',
      fromPolicy: true,
    });
    expect(responseClock(vipNormal, null, T0 + 3 * H)).toMatchObject({
      state: 'breached',
      targetHours: 2,
      label: 'Breached 1 h ago',
    });
    expect(resolutionClock(vipNormal, T0 + 10 * H)).toMatchObject({
      state: 'due_soon',
      targetHours: 12,
      label: '2 h left',
    });
    expect(resolutionClock(vipNormal, T0 + 14 * H).state).toBe('breached');
  });
});

describe('priority queue', () => {
  const rec = (id: string, priority: string, hoursAgo: number, status = 'open') => ({
    id,
    priority,
    status,
    opened_at: new Date(T0 - hoursAgo * H).toISOString(),
  });

  it('lines up open work urgent first, the closest to its target first', () => {
    const lanes = priorityQueue(
      [
        rec('a', 'normal', 1),
        rec('b', 'normal', 70),
        rec('c', 'urgent', 5),
        rec('d', 'urgent', 1),
        rec('e', 'high', 1, 'resolved'),
        rec('f', 'low', 200, 'pending'),
      ],
      T0,
    );
    expect(lanes.map((l) => l.priority)).toEqual(['urgent', 'high', 'normal', 'low']);
    expect(lanes[0]!.items.map((i) => i.record.id)).toEqual(['c', 'd']);
    expect(lanes[0]!.breached).toBe(1);
    expect(lanes[1]!.items).toHaveLength(0);
    expect(lanes[2]!.items.map((i) => i.record.id)).toEqual(['b', 'a']);
    expect(lanes[2]!.dueSoon).toBe(1);
    expect(lanes[3]!.breached).toBe(1);
  });

  it('rates how many resolved records met their target', () => {
    const resolved = (priority: string, hours: number) => ({
      priority,
      status: 'closed',
      opened_at: new Date(T0).toISOString(),
      resolved_at: new Date(T0 + hours * H).toISOString(),
    });
    expect(
      slaMetRate([resolved('urgent', 2), resolved('urgent', 6), resolved('low', 10)], T0),
    ).toBe(67);
    expect(slaMetRate([rec('x', 'low', 1)], T0)).toBeNull();
  });
});

describe('ticket thread', () => {
  const ticket = { id: 't1', description: 'Till froze', created_at: '2026-11-28T08:00:00Z' };
  const comments = [
    {
      id: 'c2',
      body: 'Restarted it',
      internal: false,
      author_id: 'u1',
      created_at: '2026-11-28T09:30:00Z',
    },
    {
      id: 'c1',
      body: 'Checking logs',
      internal: true,
      author_id: 'u2',
      created_at: '2026-11-28T09:00:00Z',
    },
    {
      id: 'c3',
      body: 'Old',
      internal: false,
      author_id: 'u1',
      status: 'archived',
      created_at: '2026-11-28T08:30:00Z',
    },
  ];

  it('starts with the request, then messages oldest first', () => {
    const thread = buildThread(ticket, comments);
    expect(thread.map((e) => [e.id, e.kind])).toEqual([
      ['request', 'request'],
      ['c3', 'reply'],
      ['c1', 'note'],
      ['c2', 'reply'],
    ]);
    expect(thread[0]!.body).toBe('Till froze');
    expect(thread[1]!.archived).toBe(true);
    expect(threadStats(thread)).toEqual({ replies: 2, notes: 1, people: 2 });
  });

  it('counts the first visible reply only', () => {
    expect(firstReplyAt({}, comments)).toBe(Date.parse('2026-11-28T09:30:00Z'));
    expect(firstReplyAt({}, [comments[1]!])).toBeNull();
    expect(firstReplyAt({ first_response_at: '2026-11-28T08:45:00Z' }, comments)).toBe(
      Date.parse('2026-11-28T08:45:00Z'),
    );
  });

  it('stops the response clock using updated_at when closed without resolved_at', () => {
    const closed = {
      priority: 'high',
      status: 'closed',
      opened_at: '2026-11-28T08:00:00Z',
      updated_at: '2026-11-28T09:00:00Z',
    };
    expect(responseClock(closed, null, T0 + 10 * H).state).toBe('met');
  });
});
