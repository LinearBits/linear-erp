import { describe, expect, it } from 'vitest';
import { setCompanyTimeZone } from '@erp/kit/days';
import {
  arrivalOf,
  atDayTime,
  daySummary,
  fittingLayouts,
  floorSummary,
  holdsAt,
  layoutOccupancy,
  timeInputValue,
  waitlist,
} from './floor';

const at = (h: number, m = 0) => new Date(2026, 10, 28, h, m);
const iso = (h: number, m = 0) => at(h, m).toISOString();

const layouts = [
  { id: 'patio', name: 'Patio', area: 'Outside', table_count: 2, seat_capacity: 4 },
  { id: 'bar', name: 'Bar', table_count: 0, seat_capacity: 0, status: 'active' },
  { id: 'old', name: 'Old room', table_count: 5, seat_capacity: 2, status: 'inactive' },
];

const reservations = [
  {
    id: 'r1',
    status: 'confirmed',
    reservation_time: iso(19),
    table_layout_id: 'patio',
    party_size: 4,
  },
  {
    id: 'r2',
    status: 'pending',
    reservation_time: iso(18, 30),
    table_layout_id: 'patio',
    party_size: 2,
  },
  {
    id: 'r3',
    status: 'scheduled',
    reservation_time: iso(21, 30),
    table_layout_id: 'patio',
    party_size: 3,
  },
  {
    id: 'r4',
    status: 'cancelled',
    reservation_time: iso(19),
    table_layout_id: 'patio',
    party_size: 6,
  },
  {
    id: 'r5',
    status: 'scheduled',
    reservation_time: iso(19),
    table_layout_id: 'bar',
    party_size: 2,
  },
  {
    id: 'r6',
    status: 'scheduled',
    reservation_time: iso(19, 30),
    table_layout_id: 'bar',
    party_size: 1,
  },
  {
    id: 'r7',
    status: 'completed',
    reservation_time: iso(13),
    table_layout_id: 'bar',
    party_size: 5,
  },
  { id: 'r8', status: 'scheduled', reservation_time: iso(20), party_size: 2 },
];

describe('floor plan', () => {
  it('holds a table for two hours either side, only while open', () => {
    expect(holdsAt(reservations[0]!, at(20, 59))).toBe(true);
    expect(holdsAt(reservations[0]!, at(21))).toBe(false);
    expect(holdsAt(reservations[3]!, at(19))).toBe(false);
  });

  it('holds a table for the minutes the seating rule gave the party', () => {
    const big = { ...reservations[0]!, turn_minutes: 150 };
    expect(holdsAt(big, at(21, 29))).toBe(true);
    expect(holdsAt(big, at(21, 30))).toBe(false);
    const small = { ...reservations[0]!, turn_minutes: 60 };
    expect(holdsAt(small, at(19, 59))).toBe(true);
    expect(holdsAt(small, at(20))).toBe(false);
    // A party that comes an hour earlier has left by then.
    expect(holdsAt(small, at(18))).toBe(false);
    expect(holdsAt(small, at(18, 1))).toBe(true);
  });

  it('keeps a seated party at its table for the slot, so its table is not offered again', () => {
    const seated = {
      id: 's',
      status: 'completed',
      reservation_time: iso(19),
      table_layout_id: 't',
    };
    expect(holdsAt(seated, at(20, 30))).toBe(true);
    expect(holdsAt(seated, at(21))).toBe(false);
    const [layout] = layoutOccupancy(
      [{ id: 't', name: 'Window', table_count: 1, seat_capacity: 4 }],
      [seated],
      at(19, 15),
    );
    expect(layout).toMatchObject({ free: 0, overbooked: false, dayBookings: 0 });
    expect(fittingLayouts([layout!], 2)).toEqual([]);
  });

  it('places bookings on their layouts at a time', () => {
    const [patio, bar, old] = layoutOccupancy(layouts, reservations, at(19));
    expect(patio).toMatchObject({ tables: 2, seatsPerTable: 4, covers: 6, free: 0 });
    expect(patio!.holding.map((r) => r.id)).toEqual(['r2', 'r1']);
    expect(patio!.dayBookings).toBe(3);
    // A layout without a table count books one table, as the server does.
    expect(bar).toMatchObject({ tables: 1, free: 0, overbooked: true });
    expect(old).toMatchObject({ active: false, free: 5 });
  });

  it('sums the open floor, leaving inactive layouts out', () => {
    const summary = floorSummary(layoutOccupancy(layouts, reservations, at(19)));
    expect(summary).toEqual({ tables: 3, seats: 8, freeTables: 0, busyTables: 3 });
  });

  it('counts the day', () => {
    expect(daySummary(reservations)).toEqual({
      bookings: 8,
      covers: 4 + 2 + 3 + 2 + 1 + 5 + 2,
      confirmed: 1,
      waiting: 5,
      seated: 1,
      cancelled: 1,
      noShow: 0,
      unassigned: 1,
    });
  });

  it('reads and writes the time picker', () => {
    expect(timeInputValue(at(9, 5))).toBe('09:05');
    expect(atDayTime('2026-11-28', '19:30')).toEqual(at(19, 30));
    expect(atDayTime('2026-11-28', '7pm')).toBeNull();
    expect(atDayTime('2026-11-28', '24:00')).toBeNull();
    expect(atDayTime('2026-11-28', '19:60')).toBeNull();
  });

  it("reads and writes the time picker on the company's clock", () => {
    setCompanyTimeZone('Asia/Kolkata');
    try {
      expect(atDayTime('2026-11-28', '19:30')?.toISOString()).toBe('2026-11-28T14:00:00.000Z');
      expect(atDayTime('2026-11-28', '00:00')?.toISOString()).toBe('2026-11-27T18:30:00.000Z');
      expect(timeInputValue(new Date('2026-11-28T14:05:00Z'))).toBe('19:35');
    } finally {
      setCompanyTimeZone(undefined);
    }
  });

  it('keeps the wall clock on the days the clocks change', () => {
    setCompanyTimeZone('America/New_York');
    try {
      expect(atDayTime('2026-03-08', '19:30')?.toISOString()).toBe('2026-03-08T23:30:00.000Z');
      expect(atDayTime('2026-11-01', '19:30')?.toISOString()).toBe('2026-11-02T00:30:00.000Z');
      expect(timeInputValue(new Date('2026-11-02T00:30:00Z'))).toBe('19:30');
    } finally {
      setCompanyTimeZone(undefined);
    }
  });
});

describe('live floor and waitlist', () => {
  const now = new Date('2026-11-28T19:00:00Z');
  const after = (min: number) => new Date(now.getTime() + min * 60_000).toISOString();

  it('says who is late, due, seated, or later', () => {
    expect(arrivalOf({ status: 'confirmed', reservation_time: after(-20) }, now)).toBe('late');
    expect(arrivalOf({ status: 'scheduled', reservation_time: after(-10) }, now)).toBe('due');
    expect(arrivalOf({ status: 'scheduled', reservation_time: after(25) }, now)).toBe('due');
    expect(arrivalOf({ status: 'scheduled', reservation_time: after(90) }, now)).toBe('later');
    expect(arrivalOf({ status: 'completed', reservation_time: after(-30) }, now)).toBe('seated');
    expect(arrivalOf({ status: 'cancelled', reservation_time: after(0) }, now)).toBe('closed');
  });

  it('lists pending parties without a table, longest wait first, and the layouts that fit them', () => {
    const list = waitlist(
      [
        { id: 'a', status: 'pending', party_size: 2, reservation_time: after(-5) },
        { id: 'b', status: 'pending', party_size: 6, reservation_time: after(-25) },
        {
          id: 'c',
          status: 'pending',
          party_size: 2,
          table_layout_id: 't1',
          reservation_time: after(-40),
        },
        { id: 'd', status: 'scheduled', party_size: 2, reservation_time: after(-40) },
        { id: 'future', status: 'pending', party_size: 3, reservation_time: after(60) },
        { id: 'invalid', status: 'pending', party_size: 3, reservation_time: 'invalid' },
      ],
      now,
    );
    expect(list.map((w) => [w.record.id, w.waitedMinutes])).toEqual([
      ['b', 25],
      ['a', 5],
    ]);
    const occupancy = layoutOccupancy(
      [
        { id: 't1', name: 'Bar', table_count: 2, seat_capacity: 2 },
        { id: 't2', name: 'Garden', table_count: 3, seat_capacity: 8 },
        { id: 't3', name: 'Closed', table_count: 3, seat_capacity: 8, status: 'inactive' },
      ],
      [{ table_layout_id: 't2', status: 'confirmed', reservation_time: after(0) }],
      now,
    );
    expect(fittingLayouts(occupancy, 6).map((l) => l.id)).toEqual(['t2']);
    expect(fittingLayouts(occupancy, 2).map((l) => l.id)).toEqual(['t1', 't2']);
  });
});
