import { describe, expect, it } from 'vitest';
import { formatFieldValue } from '@erp/kit/entity';
import { formatDate } from '@erp/kit/format';
import assets from './module';

describe('assets module', () => {
  it('shows the disposal date as the day disposeAsset dated it, in every time zone', () => {
    const register = assets.entities?.find((s) => s.id === 'register');
    const disposed = register?.fields.find((f) => f.key === 'disposed_at');
    if (!disposed) throw new Error('the register has no disposal date');
    expect(formatFieldValue(disposed, { id: 'a1', disposed_at: '2026-12-13T00:00:00Z' })).toBe(
      formatDate('2026-12-13'),
    );
  });

  it('allows archiving fixed assets from the register surface', () => {
    const register = assets.entities?.find((s) => s.id === 'register');
    expect(register?.allowDelete).toBe(true);
  });
});
