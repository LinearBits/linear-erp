import { describe, expect, it } from 'vitest';
import { ErpApiError } from '@erp-platform/api/http';
import { readUnlessRefused } from './optionalRead';

describe('readUnlessRefused', () => {
  it('answers null for a refusal, and keeps any other failure an error', async () => {
    expect(await readUnlessRefused(Promise.resolve({ id: 'c1' }))).toEqual({ id: 'c1' });
    expect(await readUnlessRefused(Promise.reject(new ErpApiError('No', 403)))).toBeNull();
    const down = new ErpApiError('Down', 503);
    await expect(readUnlessRefused(Promise.reject(down))).rejects.toBe(down);
    await expect(readUnlessRefused(Promise.reject(new TypeError('offline')))).rejects.toThrow(
      'offline',
    );
  });
});
