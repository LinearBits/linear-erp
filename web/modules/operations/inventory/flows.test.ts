import { describe, expect, it } from 'vitest';
import { actionAvailable } from '@erp/kit/actionRules';
import { reservationsSurface } from './flows';

describe('reservationsSurface', () => {
  const release = reservationsSurface.actions?.find((a) => a.id === 'release');
  const ctx = { now: new Date('2026-12-13T10:00:00Z') };

  it('offers Release hold on a till hold, not on a draft transfer’s standing hold', () => {
    if (!release) throw new Error('no release action');
    const till = { id: 'r1', status: 'active', expires_at: '2026-12-13T10:15:00Z' };
    const transfer = { id: 'r2', status: 'active', expires_at: null };
    expect(actionAvailable(release, till, ctx)).toBe(true);
    expect(actionAvailable(release, transfer, ctx)).toBe(false);
    expect(release.whenFields).toContain('expires_at');
  });
});
