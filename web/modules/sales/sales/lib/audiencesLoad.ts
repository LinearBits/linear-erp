import { listEntities } from '@erp-platform/api/client';
import { collectPages } from '@erp/kit/collectPages';
import { text } from './documents';

export async function loadGroups(signal: AbortSignal, mayReadCustomers = true) {
  const [groups, customers] = await Promise.all([
    collectPages(
      (page, size) =>
        listEntities('CustomerGroup', {
          sort: 'name',
          page,
          size,
          fields: ['id', 'name', 'discount_percentage', 'is_active', 'description'],
          signal,
        }),
      { maxPages: Infinity },
    ),
    mayReadCustomers
      ? listEntities('Customer', {
          groupBy: 'customer_group_id',
          size: 1,
          fields: ['id'],
          signal,
        }).catch((err: unknown) => {
          if (signal.aborted) throw err;
          return null;
        })
      : null,
  ]);
  const counts = customers?.groupCounts;
  if (customers && counts) {
    return {
      groups: groups.items,
      members: groups.items.map((group) => counts[text(group.id)] ?? 0),
      customers: customers.total,
      outside: counts['Ungrouped'] ?? 0,
      truncated: groups.truncated,
    };
  }
  // Older servers may not support grouping or return a partial set of counts.
  const members = groups.items.map(() => -1);
  const total = mayReadCustomers
    ? (customers?.total ??
      (await listEntities('Customer', { size: 1, fields: ['id'], signal })
        .then((result) => result.total)
        .catch((err: unknown) => {
          if (signal.aborted) throw err;
          return -1;
        })))
    : -1;
  if (total >= 0) {
    for (let start = 0; start < groups.items.length; start += 4) {
      await Promise.all(
        groups.items.slice(start, start + 4).map(async (group, index) => {
          const id = text(group.id);
          if (!id) return;
          try {
            const result = await listEntities('Customer', {
              q: id,
              searchFields: ['customer_group_id'],
              size: 1,
              fields: ['id'],
              signal,
            });
            members[start + index] = result.total;
          } catch (err) {
            if (signal.aborted) throw err;
          }
        }),
      );
    }
  }
  return {
    groups: groups.items,
    members,
    customers: total,
    outside: undefined,
    truncated: groups.truncated,
  };
}

export function loadSegments(signal: AbortSignal) {
  return collectPages(
    (page, size) =>
      listEntities('CustomerSegment', {
        sort: '-customer_count',
        page,
        size,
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
      }),
    { maxPages: Infinity },
  );
}
