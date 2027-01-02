import { useState } from 'react';
import {
  EyeIcon,
  FileTextIcon,
  LifeBuoyIcon,
  ScrollTextIcon,
  ShoppingBagIcon,
  StoreIcon,
} from 'lucide-react';
import { Btn } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import type { ErpRecord } from '@erp/kit/entity';
import { formatMoney } from '@erp/kit/format';
import { useErpCurrency } from '@erp/hooks/useErpSession';
import type { DataTableColumn } from '@erp/components/DataTable';
import { StatusChip } from '@erp/components/CommerceBlocks';
import { CustomerDocumentPreviewSheet } from '@erp/components/CustomerDocumentPreviewSheet';
import { num, text } from '../lib/customer360';
import {
  INVOICE_STATUSES,
  optionFor,
  ORDER_STATUSES,
  QUOTATION_STATUSES,
  SALE_STATUSES,
  TICKET_STATUSES,
} from '../lib/documentStatuses';
import { recordSheetPath, salesDocumentPath } from '../lib/format';
import { invoiceOwed } from '../lib/portal';
import { DateText } from './ListParts';
import { RelatedList } from './RelatedList';

export type DocumentKind = 'orders' | 'invoices' | 'quotations' | 'sales' | 'tickets';

/** "See all" in the owning module, filtered to the customer. */
const inSales = (list: string, customerId: string) => ({
  to: `${erpModulePath('sales', list)}?f.customer_id=${encodeURIComponent(customerId)}&status=all`,
  label: 'In Sales',
});

/** One kind of the customer's documents, as a profile tab. */
export function CustomerDocuments({
  kind,
  customerId,
  name,
}: {
  readonly kind: DocumentKind;
  readonly customerId: string;
  /** The customer's name; the till's sales list is searched by it. */
  readonly name: string;
}) {
  const currency = useErpCurrency();
  const [preview, setPreview] = useState<{
    readonly kind: 'invoice' | 'sale';
    readonly id: string;
    readonly openPath: string;
  } | null>(null);
  /** A figure in the company currency; `own` writes it in the row's own (an invoice's). */
  const amount = (key: string, header: string, own = false): DataTableColumn<ErpRecord> => ({
    key,
    header,
    align: 'right',
    render: (r) => (
      <span className="erp-num">
        {formatMoney(num(r[key]), (own && text(r['currency'])) || currency)}
      </span>
    ),
  });
  const date = (key: string, header: string): DataTableColumn<ErpRecord> => ({
    key,
    header,
    render: (r) => <DateText value={r[key]} />,
  });
  const filter = { customer_id: customerId };

  switch (kind) {
    case 'orders':
      return (
        <RelatedList
          key={kind}
          label="Sales orders"
          entity="SalesOrder"
          filter={filter}
          sort="-order_date"
          fields={['id', 'order_number', 'order_date', 'delivery_date', 'status', 'total']}
          recordPath={salesDocumentPath('order')}
          seeAll={inSales('orders', customerId)}
          empty={{ icon: <ShoppingBagIcon />, title: 'No orders yet' }}
          columns={[
            { key: 'order_number', header: 'Order', render: (r) => text(r['order_number']) || '—' },
            date('order_date', 'Ordered'),
            date('delivery_date', 'Delivery'),
            {
              key: 'status',
              header: 'Status',
              render: (r) => <StatusChip option={optionFor(ORDER_STATUSES, r['status'])} />,
            },
            amount('total', 'Amount'),
          ]}
        />
      );
    case 'invoices':
      return (
        <>
          <RelatedList
            key={kind}
            label="Invoices"
            entity="Invoice"
            filter={{ ...filter, invoice_type: 'sales' }}
            sort="-invoice_date"
            fields={[
              'id',
              'invoice_number',
              'invoice_date',
              'due_at',
              'status',
              'total',
              'balance_due',
              'currency',
            ]}
            recordPath={salesDocumentPath('invoice')}
            seeAll={inSales('invoices', customerId)}
            empty={{ icon: <FileTextIcon />, title: 'No invoices yet' }}
            columns={[
              {
                key: 'invoice_number',
                header: 'Invoice',
                render: (r) => text(r['invoice_number']) || 'Draft',
              },
              date('invoice_date', 'Date'),
              date('due_at', 'Due'),
              {
                key: 'status',
                header: 'Status',
                render: (r) => <StatusChip option={optionFor(INVOICE_STATUSES, r['status'])} />,
              },
              amount('total', 'Amount', true),
              {
                key: 'balance_due',
                header: 'Balance',
                align: 'right',
                render: (r) => (
                  <span className="erp-num">
                    {formatMoney(invoiceOwed(r), text(r['currency']) || currency)}
                  </span>
                ),
              },
              {
                key: '_preview',
                header: '',
                align: 'right',
                render: (r) => (
                  <Btn
                    size="xs"
                    variant="ghost"
                    icon={<EyeIcon className="size-3" />}
                    aria-label={`Preview invoice ${text(r['invoice_number']) || ''}`}
                    onClick={(e) => {
                      e.stopPropagation();
                      const rid = String(r.id ?? '');
                      if (rid) {
                        setPreview({
                          kind: 'invoice',
                          id: rid,
                          openPath: salesDocumentPath('invoice')(r) ?? '',
                        });
                      }
                    }}
                  >
                    Preview
                  </Btn>
                ),
              },
            ]}
          />
          {preview && (
            <CustomerDocumentPreviewSheet
              kind={preview.kind}
              id={preview.id}
              openPath={preview.openPath}
              onClose={() => setPreview(null)}
            />
          )}
        </>
      );
    case 'quotations':
      return (
        <RelatedList
          key={kind}
          label="Quotations"
          entity="Quotation"
          filter={filter}
          sort="-created_at"
          fields={[
            'id',
            'quotation_number',
            'created_at',
            'valid_until',
            'status',
            'total',
            'currency',
          ]}
          recordPath={salesDocumentPath('quotation')}
          seeAll={inSales('quotations', customerId)}
          empty={{ icon: <ScrollTextIcon />, title: 'No quotations yet' }}
          columns={[
            {
              key: 'quotation_number',
              header: 'Quote',
              render: (r) => text(r['quotation_number']) || 'Draft',
            },
            date('created_at', 'Date'),
            date('valid_until', 'Valid until'),
            {
              key: 'status',
              header: 'Status',
              render: (r) => <StatusChip option={optionFor(QUOTATION_STATUSES, r['status'])} />,
            },
            amount('total', 'Amount', true),
          ]}
        />
      );
    case 'sales':
      return (
        <>
          <RelatedList
            key={kind}
            label="Till sales"
            entity="Sale"
            filter={filter}
            sort="-sale_date"
            fields={['id', 'sale_number', 'sale_date', 'payment_method', 'status', 'total']}
            recordPath={recordSheetPath('pos', 'sales')}
            seeAll={{
              to: `${erpModulePath('pos', 'sales')}?q=${encodeURIComponent(name)}`,
              label: 'In Point of sale',
            }}
            empty={{ icon: <StoreIcon />, title: 'No till sales yet' }}
            columns={[
              { key: 'sale_number', header: 'Sale', render: (r) => text(r['sale_number']) || '—' },
              date('sale_date', 'Date'),
              {
                key: 'payment_method',
                header: 'Paid by',
                render: (r) => (
                  <span className="capitalize">
                    {text(r['payment_method']).replace(/_/g, ' ') || '—'}
                  </span>
                ),
              },
              {
                key: 'status',
                header: 'Status',
                render: (r) => <StatusChip option={optionFor(SALE_STATUSES, r['status'])} />,
              },
              amount('total', 'Total'),
              {
                key: '_preview',
                header: '',
                align: 'right',
                render: (r) => (
                  <Btn
                    size="xs"
                    variant="ghost"
                    icon={<EyeIcon className="size-3" />}
                    aria-label={`Preview receipt ${text(r['sale_number']) || ''}`}
                    onClick={(e) => {
                      e.stopPropagation();
                      const rid = String(r.id ?? '');
                      if (rid) {
                        setPreview({
                          kind: 'sale',
                          id: rid,
                          openPath: recordSheetPath('pos', 'sales')(r) ?? '',
                        });
                      }
                    }}
                  >
                    Receipt
                  </Btn>
                ),
              },
            ]}
          />
          {preview && (
            <CustomerDocumentPreviewSheet
              kind={preview.kind}
              id={preview.id}
              openPath={preview.openPath}
              onClose={() => setPreview(null)}
            />
          )}
        </>
      );
    case 'tickets':
      return (
        <RelatedList
          key={kind}
          label="Tickets"
          entity="Ticket"
          filter={filter}
          sort="-created_at"
          fields={['id', 'ticket_number', 'subject', 'priority', 'status', 'created_at']}
          recordPath={recordSheetPath('support', 'tickets')}
          empty={{
            icon: <LifeBuoyIcon />,
            title: 'No tickets',
            hint: 'Help-desk requests from this customer appear here.',
          }}
          columns={[
            {
              key: 'ticket_number',
              header: 'Ticket',
              render: (r) => text(r['ticket_number']) || '—',
            },
            {
              key: 'subject',
              header: 'Subject',
              render: (r) => <span className="text-ink">{text(r['subject'])}</span>,
            },
            {
              key: 'priority',
              header: 'Priority',
              render: (r) => <span className="capitalize">{text(r['priority']) || '—'}</span>,
            },
            {
              key: 'status',
              header: 'Status',
              render: (r) => <StatusChip option={optionFor(TICKET_STATUSES, r['status'])} />,
            },
            date('created_at', 'Opened'),
          ]}
        />
      );
  }
}
