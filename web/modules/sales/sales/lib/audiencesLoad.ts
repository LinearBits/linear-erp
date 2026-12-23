import { listEntities } from '@erp-platform/api/client';
import { text } from './documents';

/**
 * Members per group. Customers cannot be filtered by group on the server
 * (`customer_group_id` is not an indexed filter), so each group's members are
 * counted by searching that column for the group's full id.
 */
export async function loadGroups(signal: AbortSignal) {
  const [groups, customers] = await Promise.all([
    listEntities('CustomerGroup', {
      sort: 'name',
      size: 100,
      fields: ['id', 'name', 'discount_percentage', 'is_active', 'description'],
      signal,
    }),
    // The share of all customers is extra: a role that may read groups but
    // not customers still sees its groups (-1: the total is unknown).
    listEntities('Customer', { size: 1, fields: ['id'], signal }).catch((err: unknown) => {
      if (signal.aborted) throw err;
      return null;
    }),
  ]);
  const members = await Promise.all(
    groups.items.map(async (group) => {
      const id = text(group.id);
      if (!id) return 0;
      try {
        return (
          await listEntities('Customer', {
            q: id,
            searchFields: ['customer_group_id'],
            size: 1,
            fields: ['id'],
            signal,
          })
        ).total;
      } catch (err) {
        if (signal.aborted) throw err;
        return -1;
      }
    }),
  );
  return { groups: groups.items, members, customers: customers ? customers.total : -1 };
}

export function loadSegments(signal: AbortSignal) {
  return listEntities('CustomerSegment', {
    sort: '-customer_count',
    size: 100,
    fields: [
      'id',
      'name',
      'code',
      'customer_count',
      'avg_ltv',
      'avg_order_frequency',
      'status',
      'characteristics',
      'rules',
      'refresh_problem',
      'recommended_actions',
      'description',
    ],
    signal,
  });
}
