import { describe, expect, it } from 'vitest';
import { nextStep, readDaysNotOnTimesheet } from './notOnTimesheet';

const row = {
  attendance_id: 'a1',
  employee_id: 'e1',
  employee_name: 'Hana',
  work_date: '2026-06-08',
  attendance_hours: 10,
  timesheet_hours: 7,
  corrected_hours: 1,
  timesheet_id: 't1',
  timesheet_status: 'approved',
  paid: true,
  hourly: true,
};
const read = (change: object) => {
  const [day] = readDaysNotOnTimesheet({ items: [{ ...row, ...change }] });
  if (!day) throw new Error('the day was not read');
  return day;
};
const all = () => true;

describe('readDaysNotOnTimesheet', () => {
  it('counts the timesheet and later corrections as paid, and skips broken rows', () => {
    expect(read({}).paidHours).toBe(8);
    expect(readDaysNotOnTimesheet({ items: [{ work_date: '2026-06-08' }, null] })).toEqual([]);
    expect(readDaysNotOnTimesheet(null)).toEqual([]);
  });
});

describe('nextStep', () => {
  it('corrects the pay of a paid day with the hours really clocked', () => {
    const step = nextStep(read({}), all);
    expect(step?.label).toBe('Correct the pay');
    expect(step?.to).toContain('/payroll/correct-hours?timesheet=t1&day=2026-06-08&hours=10');
  });

  it('opens the timesheet while nothing on it is paid', () => {
    expect(nextStep(read({ paid: false }), all)?.label).toBe('Reopen it');
    const sent = nextStep(read({ paid: false, timesheet_status: 'submitted' }), all);
    expect(sent?.label).toBe('Send it back');
    expect(sent?.to).toContain('record=t1');
  });

  it('offers nothing the viewer may not do, or that changes no pay', () => {
    expect(nextStep(read({}), (p) => p !== 'payroll_runs:create')).toBeNull();
    expect(nextStep(read({ hourly: false }), all)).toBeNull();
    expect(nextStep(read({ paid: false }), () => false)).toBeNull();
  });
});
