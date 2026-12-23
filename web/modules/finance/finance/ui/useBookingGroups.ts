import { useMemo } from 'react';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { bookingGroups, type BookingGroup } from '../lib/billBooking';
import { useAccounts } from './useAccounts';

/** The accounts and draft assets a bill line can be booked to, as far as the role may see them. */
export function useBookingGroups(enabled: boolean): {
  readonly groups: readonly BookingGroup[];
  readonly note: string;
} {
  const can = useErpCan();
  const accounts = useAccounts(enabled && can('account:view'));
  const drafts = useErpResource(
    enabled && can('fixedasset:view') ? 'entity:FixedAsset:bill-drafts' : null,
    (signal) =>
      listEntities('FixedAsset', {
        filter: { status: 'draft' },
        sort: 'name',
        size: 100,
        fields: ['id', 'name', 'asset_code'],
        signal,
      }),
  );
  const groups = useMemo(
    () => bookingGroups(accounts.data?.items ?? [], drafts.data?.items ?? []),
    [accounts.data, drafts.data],
  );
  return {
    groups,
    note:
      accounts.error && !accounts.data
        ? 'The chart of accounts could not be loaded. Expense categories still work.'
        : '',
  };
}
