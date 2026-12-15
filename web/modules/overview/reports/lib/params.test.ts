import { describe, expect, it } from 'vitest';
import { withParams } from './params';

describe('withParams', () => {
  it('sets, replaces and removes keys without touching the rest', () => {
    const params = new URLSearchParams('range=7d&q=rent&page=3');
    const next = withParams(params, { range: 'custom', q: null, page: '', from: '2026-11-01' });
    expect(next.toString()).toBe('range=custom&from=2026-11-01');
  });

  it('leaves the original untouched', () => {
    const params = new URLSearchParams('view=chart');
    withParams(params, { view: null });
    expect(params.get('view')).toBe('chart');
  });
});
