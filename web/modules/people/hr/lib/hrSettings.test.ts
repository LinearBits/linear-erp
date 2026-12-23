import { describe, expect, it } from 'vitest';
import { changedSettings, needsPayAnchor, settingsChanged } from './hrSettings';

const stored: Readonly<Record<string, unknown>> = {
  weekend_days: ['friday', 'saturday'],
  pay_day: 28,
  workday_start: '09:00',
};

describe('settingsChanged', () => {
  it('is clean without a draft or with the stored values', () => {
    expect(settingsChanged(stored, null)).toBe(false);
    expect(settingsChanged(stored, { pay_day: 28, workday_start: '09:00' })).toBe(false);
  });

  it('compares weekend days as a set', () => {
    expect(settingsChanged(stored, { weekend_days: ['saturday', 'friday'] })).toBe(false);
    expect(settingsChanged(stored, { weekend_days: ['saturday'] })).toBe(true);
    expect(settingsChanged(stored, { weekend_days: ['saturday', 'sunday'] })).toBe(true);
  });

  it('compares rows one by one', () => {
    const steps = { end_of_service_tiers: [{ from_years: 0, amount: 10, unit: 'days' }] };
    expect(settingsChanged(steps, structuredClone(steps))).toBe(false);
    expect(settingsChanged(steps, { end_of_service_tiers: [] })).toBe(true);
    expect(
      settingsChanged(steps, {
        end_of_service_tiers: [{ from_years: 0, amount: 11, unit: 'days' }],
      }),
    ).toBe(true);
  });

  it('sees an edited or newly set field', () => {
    expect(settingsChanged(stored, { pay_day: 25 })).toBe(true);
    expect(settingsChanged(stored, { late_grace_minutes: 10 })).toBe(true);
  });
});

describe('changedSettings', () => {
  it('keeps only the drafted fields that differ from what was read', () => {
    expect(changedSettings(stored, null)).toEqual({});
    expect(
      changedSettings(stored, {
        pay_day: 28,
        weekend_days: ['saturday', 'friday'],
        workday_start: '',
      }),
    ).toEqual({ workday_start: '' });
  });

  it('asks for a period start only for weekly and every-two-weeks pay', () => {
    expect(needsPayAnchor('weekly')).toBe(true);
    expect(needsPayAnchor('biweekly')).toBe(true);
    expect(needsPayAnchor('semi_monthly')).toBe(false);
    expect(needsPayAnchor(undefined)).toBe(false);
  });
});
