import { describe, expect, it } from 'vitest';
import { newShiftPath, scheduleLink, shiftLink } from './paths';

describe('scheduling paths', () => {
  it('opens the shift form and records by id, encoded', () => {
    expect(newShiftPath).toMatch(/\/scheduling\/shifts\?new=1$/);
    expect(shiftLink('a b')).toMatch(/\/scheduling\/shifts\?record=a%20b$/);
    expect(scheduleLink('s/1')).toMatch(/\/scheduling\/schedules\?record=s%2F1$/);
  });
});
