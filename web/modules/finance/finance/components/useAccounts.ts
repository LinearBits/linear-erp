import type { ErpRecord } from '@erp/kit/entity';
import { listEntities } from '@erp-platform/api/client';
import type { ErpResource } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';

const PAGE_SIZE = 200;
const MAX_PAGES = 5;
const FIELDS = [
  'account_code',
  'account_name',
  'account_type',
  'account_subtype',
  'parent_id',
  'is_active',
  'is_system_account',
  'currency',
];

interface AccountList {
  readonly items: readonly ErpRecord[];
  /** More accounts exist than were read. */
  readonly truncated: boolean;
}

/** The whole chart of accounts by code (up to 1,000 accounts), shared by the finance screens. */
export function useAccounts(enabled = true): ErpResource<AccountList> {
  return useReviewResource<AccountList>(
    enabled ? 'entity:Account:finance-all' : null,
    async (signal) => {
      const items: ErpRecord[] = [];
      let total = 0;
      let more = true;
      for (let page = 1; page <= MAX_PAGES && more; page += 1) {
        const result = await listEntities('Account', {
          sort: 'account_code',
          page,
          size: PAGE_SIZE,
          fields: FIELDS,
          signal,
        });
        total = Math.max(total, result.total);
        items.push(...result.items);
        more = result.items.length > 0 && (result.hasMore || items.length < result.total);
      }
      return { items, truncated: more || items.length < total };
    },
  );
}
