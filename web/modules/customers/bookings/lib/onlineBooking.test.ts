import { describe, expect, it } from 'vitest';
import { bookingLink, draftProblem, firstHours, type BookingPageDraft } from './onlineBooking';

const draft: BookingPageDraft = {
  open: true,
  hours: [{ day: 1, from: '09:00', to: '12:00' }],
  staff_ids: ['e1'],
  service_ids: ['s1'],
  slot_minutes: 30,
  notice_hours: 2,
  days_ahead: 30,
  message: '',
};

describe('online booking settings', () => {
  it('asks for what an open page needs, and not for a closed one', () => {
    expect(draftProblem(draft)).toBe('');
    expect(draftProblem({ ...draft, service_ids: [] })).toMatch('service');
    expect(draftProblem({ ...draft, staff_ids: [] })).toMatch('who takes');
    expect(draftProblem({ ...draft, hours: [] })).toMatch('opening hours');
    expect(draftProblem({ ...draft, open: false, hours: [], staff_ids: [], service_ids: [] })).toBe(
      '',
    );
  });

  it('refuses hours that end before they start or overlap', () => {
    expect(draftProblem({ ...draft, hours: [{ day: 0, from: '12:00', to: '09:00' }] })).toMatch(
      'Sunday',
    );
    expect(
      draftProblem({ ...draft, hours: [...draft.hours, { day: 1, from: '11:00', to: '15:00' }] }),
    ).toMatch('Monday: two opening times overlap');
    expect(draftProblem({ ...draft, days_ahead: Number.NaN })).toMatch('days ahead');
    expect(draftProblem({ ...draft, notice_hours: 1.5 })).toMatch('notice');
    expect(draftProblem({ ...draft, slot_minutes: 5.5 })).toMatch('minutes');
    expect(draftProblem({ ...draft, hours: [{ day: 1, from: '09:00', to: '24:00' }] })).toBe('');
    expect(draftProblem({ ...draft, hours: [{ day: 1, from: '09:00', to: '24:30' }] })).toContain(
      'Monday',
    );
  });

  it('starts a day from the hours of another one', () => {
    expect(firstHours(draft.hours, 3)).toEqual({ day: 3, from: '09:00', to: '12:00' });
    expect(firstHours([], 3)).toEqual({ day: 3, from: '09:00', to: '17:00' });
  });

  it('has no link before the page was saved once', () => {
    expect(bookingLink('', 'https://shop.example.com')).toBe('');
    expect(bookingLink('abc', 'https://shop.example.com')).toBe(
      'https://shop.example.com/erp/book/abc',
    );
  });
});
