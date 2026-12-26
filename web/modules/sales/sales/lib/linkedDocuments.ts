import { fetchEntitiesById, listEntities } from '@erp-platform/api/client';
import type { LinkedGroup } from '../components/DocumentInspector';
import type { LinkQuery } from './documentLinks';

export const LINK_PERMISSION: Readonly<Record<LinkQuery['entity'], string>> = {
  Quotation: 'quotations:view',
  SalesOrder: 'sales_orders:view',
  Invoice: 'invoices:view',
  Return: 'returns:view',
};

const LINK_FIELDS: Readonly<Record<LinkQuery['entity'], readonly string[]>> = {
  Quotation: ['id', 'quotation_number', 'status', 'total', 'currency'],
  SalesOrder: ['id', 'order_number', 'status', 'total'],
  Invoice: ['id', 'invoice_number', 'invoice_type', 'status', 'total', 'currency'],
  Return: ['id', 'return_number', 'total', 'voided', 'created_at'],
};

/** The documents before and after one, each group read on its own so one refusal hides only itself. */
export async function loadLinks(
  queries: readonly LinkQuery[],
  signal: AbortSignal,
): Promise<readonly LinkedGroup[]> {
  return Promise.all(
    queries.map(async (query) => {
      try {
        const rows =
          'byId' in query
            ? await fetchEntitiesById(query.entity, [query.byId], signal)
            : (
                await listEntities(query.entity, {
                  filter: query.filter,
                  size: 10,
                  sort: '-created_at',
                  fields: LINK_FIELDS[query.entity],
                  signal,
                })
              ).items;
        return { query, rows, failed: false };
      } catch (error) {
        const status = (error as { status?: unknown } | null)?.status;
        return { query, rows: [], failed: true, denied: status === 401 || status === 403 };
      }
    }),
  );
}
