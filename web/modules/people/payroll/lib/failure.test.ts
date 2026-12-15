import { describe, expect, it } from 'vitest';
import { loadFailureKind } from './failure';

describe('loadFailureKind', () => {
  it('is null while every read is fine or still loading', () => {
    expect(loadFailureKind([])).toBeNull();
    expect(loadFailureKind([{ data: undefined, error: null }])).toBeNull();
    expect(loadFailureKind([{ data: { items: [] }, error: null }])).toBeNull();
  });

  it('is a card when a failed read has nothing to show', () => {
    expect(loadFailureKind([{ data: undefined, error: 'Offline' }])).toBe('card');
    expect(
      loadFailureKind([
        { data: { items: [] }, error: 'Timed out' },
        { data: undefined, error: 'Offline' },
      ]),
    ).toBe('card');
  });

  it('is a line when the failed reads keep their last rows', () => {
    expect(loadFailureKind([{ data: { items: [] }, error: 'Offline' }])).toBe('line');
    expect(
      loadFailureKind([
        { data: [], error: 'Offline' },
        { data: undefined, error: null },
      ]),
    ).toBe('line');
  });
});
