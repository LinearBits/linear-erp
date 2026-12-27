import { describe, expect, it } from 'vitest';
import { APPOINTMENT_ACTIONS, appointmentActions, noShowConfirm } from './actions';
import { noShowFeePercent } from './noShowFee';

const row = (value: unknown) => [
  { setting_key: 'reminder_hours', setting_value: '24' },
  { setting_key: 'no_show_fee_percent', setting_value: value },
];

describe('the no-show fee', () => {
  it('reads the stored percentage however it was saved', () => {
    expect(noShowFeePercent(row(25))).toBe(25);
    expect(noShowFeePercent(row('12.5'))).toBe(12.5);
    expect(noShowFeePercent(row('"50"'))).toBe(50);
    expect(noShowFeePercent(row(100))).toBe(100);
  });

  it('charges nothing when no usable value is stored', () => {
    expect(noShowFeePercent([])).toBe(0);
    for (const value of [0, '0', '', ' ', 'a lot', -5, 250, null, true, {}]) {
      expect(noShowFeePercent(row(value))).toBe(0);
    }
  });

  it('says what marking a no-show charges', () => {
    const step = (actions: typeof APPOINTMENT_ACTIONS) =>
      actions.find((action) => action.id === 'no-show')?.confirm;
    expect(step(APPOINTMENT_ACTIONS)).toBe(noShowConfirm(null));
    expect(noShowConfirm(null)).toContain('If your company charges a no-show fee');
    expect(appointmentActions(null)).toBe(APPOINTMENT_ACTIONS);
    expect(step(appointmentActions(0))).toMatch(
      /Nothing is charged for it, unless your cancellation rule asks a fee for no-shows\.$/,
    );
    const charged = appointmentActions(25);
    expect(step(charged)).toContain('Your no-show fee is 25% of the price');
    expect(step(charged)).toContain('billed for it on an invoice now');
    expect(step(charged)).toContain('If your cancellation rule names no-shows, its fee counts');
    expect(charged.map((action) => action.id)).toEqual(
      APPOINTMENT_ACTIONS.map((action) => action.id),
    );
    expect(charged.filter((action, i) => action !== APPOINTMENT_ACTIONS[i])).toHaveLength(1);
  });
});
