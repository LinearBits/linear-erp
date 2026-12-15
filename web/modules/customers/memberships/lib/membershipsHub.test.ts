import { describe, expect, it } from 'vitest';
import { expiringSoon, lapsed, tierMembersHref, tierShares, withUntiered } from './membershipsHub';

const members = [
  { id: 'a', status: 'active', expires_at: '2026-12-10' },
  { id: 'b', status: 'active', expires_at: '2026-12-01T00:00:00Z' },
  { id: 'c', status: 'suspended', expires_at: '2026-12-02' },
  { id: 'd', status: 'active', expires_at: '2026-11-01' },
  { id: 'e', status: 'active' },
];

describe('memberships hub', () => {
  it('finds memberships ending soon and ones already past their date', () => {
    expect(expiringSoon(members, '2026-11-28', '2026-12-28').map((m) => m.id)).toEqual(['b', 'a']);
    expect(lapsed(members, '2026-11-28').map((m) => m.id)).toEqual(['d']);
  });

  it('shares members across tiers', () => {
    const shares = tierShares(
      [
        { id: 's', name: 'Silver', discount_percent: 5 },
        { id: 'g', name: 'Gold', discount_percent: 10 },
      ],
      [10, 30],
      50,
    );
    expect(shares.map((s) => [s.name, s.count, s.share])).toEqual([
      ['Gold', 30, 0.6],
      ['Silver', 10, 0.2],
    ]);
  });

  it('orders tiers up the ladder and adds the members with no tier', () => {
    const tiers = [
      { id: 'g', name: 'Gold', points_required: 500 },
      { id: 's', name: 'Silver', points_required: 100 },
      { id: 'p', name: 'Platinum', points_required: 2000 },
    ];
    const shares = tierShares(tiers, [5, 20, 1], 30, 'level');
    expect(shares.map((s) => s.name)).toEqual(['Silver', 'Gold', 'Platinum']);

    const rows = withUntiered(shares, 30);
    expect(rows.at(-1)).toMatchObject({ id: '', name: 'No tier', count: 4, share: 4 / 30 });
    expect(withUntiered(shares, 26)).toBe(shares);
  });

  it('reads an end date by its calendar day, and skips one that is not a date', () => {
    const late = { id: 'x', status: 'active', expires_at: '2026-12-04T23:30:00Z' };
    expect(expiringSoon([late], '2026-12-04', '2026-12-04').map((m) => m.id)).toEqual(['x']);
    expect(lapsed([late], '2026-12-05').map((m) => m.id)).toEqual(['x']);
    expect(lapsed([{ id: 'y', status: 'active', expires_at: 'soon' }], '2026-12-05')).toEqual([]);
    expect(lapsed([{ id: 'z', status: 'active', expires_at: '2026-02-31' }], '2026-12-05')).toEqual(
      [],
    );
  });

  it('links a tier to its members, and the no-tier row to every member', () => {
    expect(tierMembersHref('/erp/m', 'g 1')).toBe('/erp/m?f.membership_tier_id=g%201&status=all');
    expect(tierMembersHref('/erp/m', '')).toBe('/erp/m');
  });
});
