import { describe, expect, it } from 'vitest';
import { readStateOf } from './readState';

describe('readStateOf', () => {
  const reload = () => undefined;

  it('loads only until the first answer, so a reload keeps what is shown', () => {
    expect(readStateOf({ data: undefined, loading: true, error: null, reload })).toEqual({
      loading: true,
      error: null,
      onRetry: reload,
    });
    expect(readStateOf({ data: [], loading: true, error: null, reload }).loading).toBe(false);
  });

  it('keeps the answer it has when a reload fails', () => {
    expect(readStateOf({ data: [], loading: false, error: 'Offline', reload }).error).toBeNull();
  });

  it('passes a failure through with its retry', () => {
    const state = readStateOf({ data: undefined, loading: false, error: 'Offline', reload });
    expect(state.error).toBe('Offline');
    expect(state.onRetry).toBe(reload);
  });
});
