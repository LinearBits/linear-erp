import { describe, expect, it } from 'vitest';
import {
  daysUntil,
  dueLabel,
  readStaffDates,
  toStaffContract,
  toStaffDocument,
} from './staffDocuments';

describe('staff documents', () => {
  it('names a document by its kind, and another document by its own name', () => {
    expect(
      toStaffDocument({ id: 'd1', doc_type: 'work_permit', expires_on: '2027-01-20' }),
    ).toEqual({
      id: 'd1',
      type: 'work_permit',
      label: 'Work permit',
      number: '',
      expires: '2027-01-20',
      status: 'pending',
      reason: '',
    });
    expect(toStaffDocument({ id: 'd2', doc_type: 'other', title: 'Badge' })?.label).toBe('Badge');
    expect(toStaffDocument({ doc_type: 'passport' })).toBeNull();
    expect(
      toStaffContract({ id: 'c1', contract_type: 'fixed_term', starts_on: '2026-01-01' }),
    ).toEqual({ id: 'c1', label: 'Fixed term', starts: '2026-01-01', ends: null });
  });

  it('says what runs out and leaves out what it does not know', () => {
    const row = {
      record_id: 'r',
      employee_id: 'e',
      employee_name: 'Sami',
      due_on: '2027-01-20',
      days_left: 9,
    };
    const dates = readStaffDates({
      dates: [
        { ...row, kind: 'document', what: 'work_permit' },
        { ...row, kind: 'document', what: 'Badge' },
        { ...row, kind: 'contract', what: 'fixed_term' },
        { ...row, kind: 'probation', what: '' },
        { ...row, kind: 'training', what: 'First aid' },
        { ...row, kind: 'birthday', what: 'x' },
        { ...row, kind: 'document', what: 'passport', due_on: '' },
      ],
    });
    expect(dates.map((d) => d.what)).toEqual([
      'Work permit',
      'Badge',
      'Fixed term contract',
      'Probation',
      'First aid',
    ]);
    expect(readStaffDates(null)).toEqual([]);
  });

  it('uses the company day to recover missing or inconsistent day counts', () => {
    const row = { kind: 'document', employee_id: 'e', record_id: 'd', due_on: '2026-03-01' };
    expect(
      readStaffDates({ today: '2026-02-28', dates: [row, { ...row, days_left: 0 }] }).map(
        (date) => date.daysLeft,
      ),
    ).toEqual([1, 1]);
    expect(readStaffDates({ dates: [row, { ...row, days_left: 'bad' }] })).toEqual([]);
  });

  it('counts the days and says how urgent they are', () => {
    expect(daysUntil('2027-03-01', '2027-02-27')).toBe(2);
    expect(daysUntil('2026-12-31', '2027-01-01')).toBe(-1);
    expect(dueLabel(45, '2027-01-20')).toMatchObject({ label: '45 days left', tone: 'neutral' });
    expect(dueLabel(30, '2027-01-20')).toMatchObject({ label: '30 days left', tone: 'warn' });
    expect(dueLabel(1, '2027-01-20')).toMatchObject({ label: 'Runs out tomorrow', tone: 'bad' });
    expect(dueLabel(0, '2027-01-20').label).toBe('Runs out today');
    expect(dueLabel(-3, '2027-01-20').label).toMatch(/^Ran out /);
  });
});
