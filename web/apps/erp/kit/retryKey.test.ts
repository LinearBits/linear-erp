import { describe, expect, it } from 'vitest';
import { createRetryKey, isSettledFailure } from './retryKey';

describe('createRetryKey', () => {
  it('keeps the key while the outcome is unknown or the first attempt still runs', () => {
    const retry = createRetryKey();
    const key = retry.keyFor('a');
    for (const status of [0, 409, 429, 500, 503]) {
      retry.settle({ status });
      expect(retry.keyFor('a')).toBe(key);
    }
    retry.settle(new DOMException('aborted', 'AbortError'));
    expect(retry.keyFor('a')).toBe(key);
  });

  it('drops the key after a success, a kept refusal, a new request, or a reset', () => {
    const retry = createRetryKey();
    const first = retry.keyFor('a');
    retry.settle();
    const second = retry.keyFor('a');
    expect(second).not.toBe(first);
    retry.settle({ status: 422 });
    const third = retry.keyFor('a');
    expect(third).not.toBe(second);
    expect(retry.keyFor('b')).not.toBe(third);
    retry.reset();
    expect(retry.keyFor('b')).not.toBe(third);
  });

  it('treats only answers the server stores under the key as settled', () => {
    expect(isSettledFailure({ status: 400 })).toBe(true);
    expect(isSettledFailure({ status: 404 })).toBe(true);
    expect(isSettledFailure({ status: 403 })).toBe(false);
    expect(isSettledFailure({ status: 409 })).toBe(false);
    expect(isSettledFailure({ status: 502 })).toBe(false);
    expect(isSettledFailure(new Error('offline'))).toBe(false);
  });
});
