import { describe, expect, it } from 'vitest';
import { nextFocusId } from './records';

describe('nextFocusId', () => {
  const ids = ['a', 'b', 'c', 'd'];

  it('moves to the row after the removed ones', () => {
    expect(nextFocusId(ids, ['b'])).toBe('c');
    expect(nextFocusId(ids, ['b', 'c'])).toBe('d');
  });

  it('falls back to the nearest row before them, then to nothing', () => {
    expect(nextFocusId(ids, ['d'])).toBe('c');
    expect(nextFocusId(ids, ['c', 'd'])).toBe('b');
    expect(nextFocusId(ids, ids)).toBeNull();
    expect(nextFocusId(ids, ['z'])).toBeNull();
  });
});
