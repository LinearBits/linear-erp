import { localDayStart } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { callErpFunction, erpRequest, listEntities } from '@erp-platform/api/client';
import { ErpApiError, unwrapData } from '@erp-platform/api/http';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { customerPoints, pointValueOf, tierMix } from './loyaltyHub';

/** The hub's reads: the ledger over a window, the accounts, and the programs. */

const LEDGER_PAGE = 200;
const LEDGER_PAGES = 5;
/** The most ledger entries the hub reads for a window. */
export const LEDGER_CAP = LEDGER_PAGE * LEDGER_PAGES;
/** The newest accounts the tier ladder places. */
export const LADDER_SAMPLE = 200;
const TOP_MEMBERS = 8;
/** The most tiers one answer splits the accounts by. */
const TIER_VALUES = 100;

/** Every ledger entry since `from`, a page at a time up to the cap. */
async function loadLedger(from: string, signal: AbortSignal) {
  const rows: ErpRecord[] = [];
  for (let page = 1; page <= LEDGER_PAGES; page += 1) {
    const batch = await listEntities('LoyaltyLedger', {
      filter: { created_at: { $gte: localDayStart(from) } },
      sort: '-created_at',
      page,
      size: LEDGER_PAGE,
      fields: [
        'id',
        'customer_id',
        'transaction_type',
        'points',
        'reference_type',
        'awarded_at',
        'created_at',
      ],
      signal,
    });
    rows.push(...batch.items);
    if (batch.items.length < LEDGER_PAGE || rows.length >= batch.total) {
      return { rows, capped: false };
    }
  }
  return { rows, capped: true };
}

/** The points ledger since `from` (when the viewer may read it). */
export function useHubLedger(from: string, enabled: boolean) {
  return useErpResource(enabled ? `entity:LoyaltyLedger:hub:${from}` : null, (signal) =>
    loadLedger(from, signal),
  );
}

const ACCOUNT_FIELDS = [
  'id',
  'customer_id',
  'tier',
  'tier_id',
  'total_points',
  'total_earned',
  'total_redeemed',
  'status',
];

/** Null when the viewer's role hides what the figure is made of. */
async function unlessHidden<T>(read: Promise<T>): Promise<T | null> {
  try {
    return await read;
  } catch (err) {
    if (err instanceof ErpApiError && err.status === 403) return null;
    throw err;
  }
}

/**
 * Figures over every account (how many, the active ones, the split by tier,
 * the points left to spend, the largest balances) and the newest accounts.
 */
export function useHubAccounts() {
  return useErpResource('entity:LoyaltyAccount:hub', async (signal) => {
    const [sample, leaders, byTier, outstanding] = await Promise.all([
      listEntities('LoyaltyAccount', {
        sort: '-created_at',
        size: LADDER_SAMPLE,
        fields: ACCOUNT_FIELDS,
        signal,
      }),
      listEntities('LoyaltyAccount', {
        filter: { status: 'active' },
        sort: '-total_points',
        size: TOP_MEMBERS,
        fields: ACCOUNT_FIELDS,
        signal,
      }),
      unlessHidden(listEntities('LoyaltyAccount', { size: TIER_VALUES, groupBy: 'tier', signal })),
      unlessHidden(callErpFunction<{ points: number }>('getLoyaltyPointsOutstanding', {}, signal)),
    ]);
    return {
      sample: sample.items,
      total: sample.total,
      active: leaders.total,
      leaders: leaders.items,
      tiers: byTier?.groupCounts ? tierMix(byTier.groupCounts) : null,
      outstanding: outstanding?.points ?? null,
    };
  });
}

/**
 * The first programs by name, and what a point is worth: the value of the
 * oldest active program that gives points one, as checkout prices them (0
 * when none does). Read when the viewer may read programs.
 */
export function useHubPrograms(enabled: boolean) {
  return useErpResource(enabled ? 'entity:LoyaltyProgram:hub' : null, async (signal) => {
    const [listed, active] = await Promise.all([
      listEntities('LoyaltyProgram', {
        sort: 'name',
        size: 10,
        fields: ['id', 'name', 'points_per_unit', 'redemption_rate', 'status'],
        signal,
      }),
      listEntities('LoyaltyProgram', {
        filter: { status: 'active' },
        sort: 'created_at',
        size: 50,
        fields: ['id', 'redemption_rate', 'status', 'created_at'],
        signal,
      }),
    ]);
    return { items: listed.items, total: listed.total, pointValue: pointValueOf(active.items) };
  });
}

/** Membership tiers for the ladder, by name (when memberships is enabled and readable). */
export function useLadderTiers(enabled = true) {
  return useErpResource(enabled ? 'entity:MembershipTier:loyalty-ladder' : null, (signal) =>
    listEntities('MembershipTier', {
      sort: 'name',
      size: 50,
      fields: ['id', 'name', 'points_required', 'discount_percent', 'status'],
      signal,
    }),
  );
}

/** The customer's points account (`GET /loyalty/points/{id}`); null when not enrolled. */
async function fetchAccount(
  customerId: string,
  signal: AbortSignal,
): Promise<Record<string, unknown> | null> {
  try {
    return unwrapData<Record<string, unknown> | null>(
      await erpRequest(`/api/v1/loyalty/points/${encodeURIComponent(customerId)}`, { signal }),
    );
  } catch (err) {
    if (err instanceof ErpApiError && err.status === 404) return null;
    throw err;
  }
}

/** One customer's points account: balance, tier, and lifetime totals. */
export function useCustomerPoints(customerId: string) {
  return useErpResource(`loyalty:customer:${customerId}`, async (signal) =>
    customerPoints(await fetchAccount(customerId, signal)),
  );
}

/** The entries on one page of a customer's points history. */
export const CUSTOMER_LEDGER_PAGE = 15;

/** One page of a customer's points, newest first. */
export function useCustomerLedger(
  customerId: string,
  page: number,
  filters: { readonly type: string; readonly from: string },
) {
  const { type, from } = filters;
  return useErpResource(
    `entity:LoyaltyLedger:customer:${customerId}:${type}:${from}:${page}`,
    (signal) =>
      listEntities('LoyaltyLedger', {
        filter: {
          customer_id: customerId,
          ...(type && { transaction_type: type }),
          ...(from && { created_at: { $gte: localDayStart(from) } }),
        },
        sort: '-created_at',
        page: page + 1,
        size: CUSTOMER_LEDGER_PAGE,
        fields: [
          'id',
          'transaction_type',
          'reference_type',
          'points',
          'balance_after',
          'created_at',
        ],
        signal,
      }),
  );
}

/** One customer's balance while `enabled` (the adjust sheet is open on them). */
export function usePointsBalance(customerId: string, enabled: boolean) {
  return useErpResource(
    enabled && customerId ? `loyalty:adjust-balance:${customerId}` : null,
    async (signal) => customerPoints(await fetchAccount(customerId, signal))?.balance ?? null,
  );
}
