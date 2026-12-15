import { describe, expect, it } from 'vitest';
import {
  arrivalBadge,
  guestName,
  isClosed,
  matchesBooking,
  partySize,
  timeLabel,
  timePassed,
  waitedLabel,
} from './labels';

const now = new Date('2026-12-01T19:00:00Z');
const at = (minutes: number) => new Date(now.getTime() + minutes * 60_000).toISOString();

describe('reservation labels', () => {
  it('names the guest from the booking, then the customer', () => {
    const refs = new Map([['c1', 'Ada Lovelace']]);
    expect(guestName({ id: 'a', name: '  Party of Ada ', customer_id: 'c1' }, refs)).toBe(
      'Party of Ada',
    );
    expect(guestName({ id: 'b', customer_id: 'c1' }, refs)).toBe('Ada Lovelace');
    expect(guestName({ id: 'c' }, refs)).toBe('Guest');
  });

  it('reads the party size and the time', () => {
    expect(partySize({ id: 'a', party_size: '4' })).toBe(4);
    expect(partySize({ id: 'b', party_size: -2 })).toBe(0);
    expect(timeLabel({ id: 'c' })).toBe('—');
    expect(timeLabel({ id: 'd', reservation_time: at(0) })).not.toBe('—');
  });

  it('knows when the time has passed and when a booking is closed', () => {
    expect(timePassed({ id: 'a', reservation_time: at(-1) }, now.getTime())).toBe(true);
    expect(timePassed({ id: 'b', reservation_time: at(5) }, now.getTime())).toBe(false);
    expect(timePassed({ id: 'c' }, now.getTime())).toBe(false);
    expect(isClosed({ id: 'd', status: 'No_Show' })).toBe(true);
    expect(isClosed({ id: 'e', status: 'confirmed' })).toBe(false);
  });

  it('badges late and due parties on the live floor only', () => {
    expect(
      arrivalBadge({ id: 'a', status: 'confirmed', reservation_time: at(-30) }, now)?.label,
    ).toBe('Late');
    expect(
      arrivalBadge({ id: 'b', status: 'confirmed', reservation_time: at(10) }, now)?.label,
    ).toBe('Due');
    expect(
      arrivalBadge({ id: 'c', status: 'confirmed', reservation_time: at(120) }, now),
    ).toBeUndefined();
    expect(
      arrivalBadge({ id: 'd', status: 'confirmed', reservation_time: at(-30) }, null),
    ).toBeUndefined();
  });

  it('finds a booking by guest, phone or table', () => {
    const refs = new Map([
      ['c1', 'Ada Lovelace'],
      ['l1', 'Terrace'],
    ]);
    const booking = {
      id: 'a',
      customer_id: 'c1',
      contact_phone: '555 0101',
      table_layout_id: 'l1',
    };
    expect(matchesBooking(booking, refs, '  ')).toBe(true);
    expect(matchesBooking(booking, refs, 'lovelace')).toBe(true);
    expect(matchesBooking(booking, refs, '0101')).toBe(true);
    expect(matchesBooking(booking, refs, 'TERR')).toBe(true);
    expect(matchesBooking(booking, refs, 'cellar')).toBe(false);
  });

  it('says how long a party has waited', () => {
    expect(waitedLabel(0)).toBe('just now');
    expect(waitedLabel(12)).toBe('12 min');
    expect(waitedLabel(65)).toBe('1 h 5 min');
  });
});
