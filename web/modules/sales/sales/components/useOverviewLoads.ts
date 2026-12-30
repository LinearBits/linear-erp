import { oldestRead, readTimeOf } from '@erp/kit/format';
import { addDays } from '@erp/kit/days';
import { callErpFunction } from '@erp-platform/api/client';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpBootstrap, useErpCan } from '@erp/hooks/useErpSession';
import {
  loadBilled,
  loadOrders,
  loadPreviousInvoices,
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
export function useOverviewLoads(from: string, comparisonDays = 0) {
  const can = useErpCan();
  const enabled = useErpBootstrap().data?.enabledModules;
  const financeOn = !enabled || enabled.size === 0 || enabled.has('finance');
  const quotesOn = can('quotations:view');
  const ordersOn = can('sales_orders:view');
  const invoicesOn = financeOn && can('invoices:view');

  const quotes = useReviewResource(
    quotesOn ? `entity:Quotation:sales-overview:${from}` : null,
    (signal) => loadQuotations(from, signal),
  );
  const orders = useReviewResource(
    ordersOn ? `entity:SalesOrder:sales-overview:${from}` : null,
    (signal) => loadOrders(from, signal),
  );
  const billed = useReviewResource(
    invoicesOn ? `entity:Invoice:sales-overview:${from}` : null,
    (signal) => loadBilled(from, signal),
  );
  const previousFrom = addDays(from, -comparisonDays);
  const previous = useReviewResource(
    invoicesOn && comparisonDays > 0
      ? `entity:Invoice:sales-overview-previous:${previousFrom}:${from}`
      : null,
    (signal) => loadPreviousInvoices(previousFrom, addDays(from, -1), signal),
  );
  const unpaid = useReviewResource(
    invoicesOn ? 'entity:Invoice:sales-overview-unpaid' : null,
    loadUnpaid,
  );
  const orderMetrics = useReviewResource(
    ordersOn ? 'fn:getSalesOrderMetrics:sales-overview' : null,
    (signal) => callErpFunction<DocumentCounts>('getSalesOrderMetrics', {}, signal),
  );
  const quoteMetrics = useReviewResource(
    quotesOn ? 'fn:getQuotationMetrics:sales-overview' : null,
    (signal) => callErpFunction<DocumentCounts>('getQuotationMetrics', {}, signal),
  );
  const recentTillSales = useReviewResource(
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
    if (invoicesOn && comparisonDays > 0) previous.reload();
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
    previous,
    unpaid,
    orderMetrics,
    quoteMetrics,
    recentTillSales,
    updatedAt,
    refresh,
  };
}
