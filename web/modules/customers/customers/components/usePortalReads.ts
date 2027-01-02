import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useBackendModuleOn } from '@erp/components/ErpRegistry';
import { fetchLoyaltyBalance } from '../lib/customerApi';

/**
 * What the portal reads for one customer: the latest purchases, orders,
 * invoices, subscriptions, and tickets, the points balance, and the rewards
 * on offer — each only when the tenant runs the module and the viewer may
 * read it (the `…On` flags).
 */
export function usePortalReads(customerId: string) {
  const can = useErpCan();
  const on = useBackendModuleOn();
  const salesOn = on('pos') && can('sales:view');
  const ordersOn = can('sales_orders:view');
  const invoicesOn = can('invoices:view');
  const subscriptionsOn = on('subscriptions') && can('customer_subscriptions:view');
  const ticketsOn = on('tickets') && can('tickets:view');
  const loyaltyOn = on('loyalty') && can('loyalty_accounts:view');

  const sales = useErpResource(
    customerId && salesOn ? `portal:sales:${customerId}` : null,
    (signal) =>
      listEntities('Sale', {
        filter: { customer_id: customerId },
        sort: '-sale_date',
        size: 50,
        fields: ['id', 'invoice_number', 'sale_number', 'sale_date', 'total', 'currency', 'status'],
        signal,
      }),
  );

  const orders = useErpResource(
    customerId && ordersOn ? `portal:orders:${customerId}` : null,
    (signal) =>
      listEntities('SalesOrder', {
        filter: { customer_id: customerId },
        sort: '-order_date',
        size: 50,
        fields: ['id', 'order_number', 'order_date', 'total', 'currency', 'status'],
        signal,
      }),
  );

  const invoices = useErpResource(
    customerId && invoicesOn ? `portal:invoices:${customerId}` : null,
    (signal) =>
      listEntities('Invoice', {
        filter: { customer_id: customerId, invoice_type: 'sales' },
        sort: '-invoice_date',
        size: 50,
        fields: [
          'id',
          'invoice_number',
          'invoice_date',
          'total',
          'balance_due',
          'currency',
          'exchange_rate',
          'sale_id',
          'status',
        ],
        signal,
      }),
  );

  const subscriptions = useErpResource(
    customerId && subscriptionsOn ? `portal:subscriptions:${customerId}` : null,
    (signal) =>
      listEntities('CustomerSubscription', {
        filter: { customer_id: customerId },
        sort: '-created_at',
        size: 25,
        signal,
      }),
  );

  const tickets = useErpResource(
    customerId && ticketsOn ? `portal:tickets:${customerId}` : null,
    (signal) =>
      listEntities('Ticket', {
        filter: { customer_id: customerId },
        sort: '-created_at',
        size: 25,
        fields: ['id', 'ticket_number', 'subject', 'status', 'priority', 'created_at'],
        signal,
      }),
  );

  const loyalty = useErpResource(
    customerId && loyaltyOn ? `portal:loyalty:${customerId}` : null,
    (signal) => fetchLoyaltyBalance(customerId, signal),
  );

  const loyaltyRewards = useErpResource(loyaltyOn ? 'portal:loyalty-rewards' : null, (signal) =>
    listEntities('LoyaltyReward', {
      filter: { status: 'available' },
      size: 20,
      signal,
    }),
  );

  return {
    salesOn,
    ordersOn,
    invoicesOn,
    subscriptionsOn,
    ticketsOn,
    loyaltyOn,
    sales,
    orders,
    invoices,
    subscriptions,
    tickets,
    loyalty,
    loyaltyRewards,
  };
}
