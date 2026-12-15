import { describe, expect, it } from 'vitest';
import { stepHistory, withSnapshot } from './useGraphHistory';

describe('withSnapshot', () => {
  it('puts the snapshot on top', () => {
    expect(withSnapshot([1, 2], 3)).toEqual([1, 2, 3]);
    expect(withSnapshot([], 'a')).toEqual(['a']);
  });

  it('keeps only the newest 25 snapshots', () => {
    const full = Array.from({ length: 25 }, (_, i) => i);
    const next = withSnapshot(full, 25);
    expect(next).toHaveLength(25);
    expect(next[0]).toBe(1);
    expect(next[24]).toBe(25);
  });
});

describe('stepHistory', () => {
  it('undoes to the newest snapshot and keeps the current canvas for redo', () => {
    expect(stepHistory({ undo: ['a', 'b'], redo: [] }, 'undo', 'now')).toEqual({
      target: 'b',
      stacks: { undo: ['a'], redo: ['now'] },
    });
  });

  it('redoes to the newest redo snapshot and keeps the current canvas for undo', () => {
    expect(stepHistory({ undo: ['a'], redo: ['c', 'b'] }, 'redo', 'now')).toEqual({
      target: 'b',
      stacks: { undo: ['a', 'now'], redo: ['c'] },
    });
  });

  it('adds exactly one snapshot per step, so one undo needs one redo', () => {
    const undone = stepHistory({ undo: ['a'], redo: [] }, 'undo', 'b');
    expect(undone?.stacks.redo).toEqual(['b']);
    const redone = undone && stepHistory(undone.stacks, 'redo', 'a');
    expect(redone).toEqual({ target: 'b', stacks: { undo: ['a'], redo: [] } });
  });

  it('does nothing with an empty stack', () => {
    expect(stepHistory({ undo: [], redo: ['x'] }, 'undo', 'now')).toBeNull();
    expect(stepHistory({ undo: ['x'], redo: [] }, 'redo', 'now')).toBeNull();
  });
});
