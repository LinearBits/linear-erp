import { describe, expect, it } from 'vitest';
import { commentsResourceKey, orderComments } from './comments';

describe('record comments', () => {
  it('keys each discussion by its record', () => {
    expect(commentsResourceKey('task', 't1')).toBe('entity:Comment:task:t1');
  });

  it('puts pinned comments first, then the newest', () => {
    const rows = [
      { id: 'a', created_at: '2026-11-01T10:00:00Z' },
      { id: 'b', created_at: '2026-11-03T10:00:00Z' },
      { id: 'c', created_at: '2026-10-01T10:00:00Z', is_pinned: true },
      { id: 'd', created_at: '2026-11-02T10:00:00Z' },
    ];
    expect(orderComments(rows).map((r) => r.id)).toEqual(['c', 'b', 'd', 'a']);
  });

  it('leaves the given list as it was', () => {
    const rows = [
      { id: 'a', created_at: '2026-11-01T10:00:00Z' },
      { id: 'b', created_at: '2026-11-03T10:00:00Z' },
    ];
    orderComments(rows);
    expect(rows.map((r) => r.id)).toEqual(['a', 'b']);
  });
});
