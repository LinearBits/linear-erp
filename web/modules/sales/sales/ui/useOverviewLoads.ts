import { oldestRead, readTimeOf } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import {
  loadBilled,
  loadOrders,
  loadQuotations,
  loadUnpaid,
  type DocumentCounts,
  type RecentTillSales,
} from '../lib/overviewLoad';

/**
 * The sales overview's reads for the window that starts on `from`, each made
 * only for those who may open its list, and one refresh for all of them.
 * `updatedAt` is the oldest of the document reads the viewer sees, once all
 * of them have landed; a read the server refused is left out.
 */
export function useOverviewLoads(from: string) {
  const can = useErpCan();
  const quotesOn = can('quotations:view');
  const ordersOn = can('sales_orders:view');
  const invoicesOn = can('invoices:view');

  const quotes = useErpResource(
    quotesOn ? `entity:Quotation:sales-overview:${from}` : null,
    (signal) => loadQuotations(from, signal),
  );
  const orders = useErpResource(
    ordersOn ? `entity:SalesOrder:sales-overview:${from}` : null,
    (signal) => loadOrders(from, signal),
  );
  const billed = useErpResource(
    invoicesOn ? `entity:Invoice:sales-overview:${from}` : null,
    (signal) => loadBilled(from, signal),
  );
  const unpaid = useErpResource(
    invoicesOn ? 'entity:Invoice:sales-overview-unpaid' : null,
    loadUnpaid,
  );
  const orderMetrics = useErpResource(
    ordersOn ? 'fn:getSalesOrderMetrics:sales-overview' : null,
    (signal) => callErpFunction<DocumentCounts>('getSalesOrderMetrics', {}, signal),
  );
  const quoteMetrics = useErpResource(
    quotesOn ? 'fn:getQuotationMetrics:sales-overview' : null,
    (signal) => callErpFunction<DocumentCounts>('getQuotationMetrics', {}, signal),
  );
  const recentTillSales = useErpResource(
    can('sales:view') ? 'fn:getRecentSales:sales-overview' : null,
    (signal) => callErpFunction<RecentTillSales>('getRecentSales', { limit: 5 }, signal),
  );

  const updatedAt = oldestRead(
    readTimeOf(quotes),
    readTimeOf(orders),
    readTimeOf(billed),
    readTimeOf(unpaid),
  );

  const refresh = () => {
    quotes.reload();
    orders.reload();
    billed.reload();
    unpaid.reload();
    orderMetrics.reload();
    quoteMetrics.reload();
    recentTillSales.reload();
  };

  return {
    quotesOn,
    ordersOn,
    invoicesOn,
    quotes,
    orders,
    billed,
    unpaid,
    orderMetrics,
    quoteMetrics,
    recentTillSales,
    updatedAt,
    refresh,
  };
}
