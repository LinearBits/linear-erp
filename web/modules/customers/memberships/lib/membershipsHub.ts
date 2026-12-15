import { isoDayOf } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';

/** Membership figures: members per tier and memberships about to lapse. */

const day = (value: unknown): string => isoDayOf(value) ?? '';

/** Active members whose membership ends from `today` to `horizon`, soonest first. */
export function expiringSoon(
  members: readonly ErpRecord[],
  today: string,
  horizon: string,
): readonly ErpRecord[] {
  return members
    .filter((member) => {
      const ends = day(member['expires_at']);
      return (
        String(member['status'] ?? '').toLowerCase() === 'active' &&
        ends >= today &&
        ends <= horizon
      );
    })
    .sort((a, b) => day(a['expires_at']).localeCompare(day(b['expires_at'])));
}

/** Active members whose end date has passed: they still hold the tier until someone acts. */
export function lapsed(members: readonly ErpRecord[], today: string): readonly ErpRecord[] {
  return members.filter((member) => {
    const ends = day(member['expires_at']);
    return String(member['status'] ?? '').toLowerCase() === 'active' && ends !== '' && ends < today;
  });
}

export interface TierShare {
  /** Empty for the "No tier" row. */
  readonly id: string;
  readonly name: string;
  readonly discount: number;
  /** Points that reach the tier. */
  readonly points: number;
  readonly count: number;
  readonly share: number;
}

/** Most members first, or up the tier ladder by the points that reach each. */
export type TierOrder = 'members' | 'level';

/** Each tier's members (counts from the server) and its share of all members. */
export function tierShares(
  tiers: readonly ErpRecord[],
  counts: readonly number[],
  total: number,
  order: TierOrder = 'members',
): readonly TierShare[] {
  return tiers
    .map((tier, i) => ({
      id: String(tier.id ?? ''),
      name: String(tier['name'] ?? '').trim() || 'Tier',
      discount: Number(tier['discount_percent']) || 0,
      points: Number(tier['points_required']) || 0,
      count: counts[i] ?? 0,
      share: total > 0 ? (counts[i] ?? 0) / total : 0,
    }))
    .sort(
      (a, b) =>
        (order === 'level' ? a.points - b.points : b.count - a.count) ||
        a.name.localeCompare(b.name),
    );
}

/** `shares` with the members who hold no tier as a last row, when there are any. */
export function withUntiered(shares: readonly TierShare[], total: number): readonly TierShare[] {
  const untiered = Math.max(0, total - shares.reduce((sum, tier) => sum + tier.count, 0));
  if (untiered === 0) return shares;
  return [
    ...shares,
    { id: '', name: 'No tier', discount: 0, points: 0, count: untiered, share: untiered / total },
  ];
}

/** The members list narrowed to one tier, or the whole list for the "No tier" row. */
export function tierMembersHref(list: string, tierId: string): string {
  return tierId ? `${list}?f.membership_tier_id=${encodeURIComponent(tierId)}&status=all` : list;
}
