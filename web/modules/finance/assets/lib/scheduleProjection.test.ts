import { describe, expect, it } from 'vitest';
import { scheduleProjection } from './scheduleProjection';

const schedule = {
  id: 's1',
  method: 'straight_line',
  useful_life_months: 3,
  salvage_value: 0,
  start_date: '2026-01-01',
};
const asset = { id: 'a1', purchase_cost: 300 };
const entries = [{ id: 'e1', period_label: '2026-01', amount: 100 }];

describe('scheduleProjection', () => {
  it('waits for posted months the viewer may read', () => {
    expect(scheduleProjection(schedule, asset, { readable: true, entries: undefined })).toBeNull();
  });

  it('projects from the posted months once they arrive', () => {
    const projection = scheduleProjection(schedule, asset, { readable: true, entries });
    expect(projection?.months.map((m) => [m.month, m.posted])).toEqual([
      ['2026-01', true],
      ['2026-02', false],
      ['2026-03', false],
    ]);
    expect(projection?.posted).toBe(100);
  });

  it('depreciates what the asset’s earlier schedules left, as the server posts it', () => {
    const projection = scheduleProjection(schedule, asset, {
      readable: true,
      entries: [
        { id: 'p1', schedule_id: 's0', period_label: '2025-11', amount: 60 },
        { id: 'p2', schedule_id: 's0', period_label: '2025-12', amount: 60 },
        { id: 'e1', schedule_id: 's1', period_label: '2026-01', amount: 60 },
      ],
    });
    expect(projection?.depreciable).toBe(180);
    expect(projection?.months.map((m) => [m.month, m.charge, m.bookValue, m.posted])).toEqual([
      ['2026-01', 60, 120, true],
      ['2026-02', 60, 60, false],
      ['2026-03', 60, 0, false],
    ]);
  });

  it('gives the plan from the start when the posted months cannot be read', () => {
    const projection = scheduleProjection(schedule, asset, { readable: false, entries });
    expect(projection?.months.every((m) => !m.posted)).toBe(true);
    expect(projection?.months).toHaveLength(3);
    expect(projection?.endsIn).toBe('2026-03');
  });

  it('draws nothing without the schedule or its asset', () => {
    expect(scheduleProjection(undefined, asset, { readable: true, entries })).toBeNull();
    expect(scheduleProjection(schedule, undefined, { readable: true, entries })).toBeNull();
  });

  it('omits future projections when schedule is posted or asset is disposed', () => {
    const postedProj = scheduleProjection(
      { ...schedule, status: 'posted' },
      asset,
      { readable: true, entries },
    );
    expect(postedProj?.months).toHaveLength(1);
    expect(postedProj?.months[0]?.posted).toBe(true);

    const disposedProj = scheduleProjection(
      { ...schedule, status: 'active' },
      { ...asset, status: 'disposed' },
      { readable: true, entries },
    );
    expect(disposedProj?.months).toHaveLength(1);
  });

  it('projects in the company currency’s decimals, as the server posts them', () => {
    const yen = scheduleProjection(
      { ...schedule, start_date: '2026-01-01' },
      { id: 'a1', purchase_cost: 1000 },
      { readable: true, entries: [] },
      0,
    );
    expect(yen?.months.map((m) => m.charge)).toEqual([333, 334, 333]);
    expect(yen?.months.at(-1)?.bookValue).toBe(0);
  });
});
