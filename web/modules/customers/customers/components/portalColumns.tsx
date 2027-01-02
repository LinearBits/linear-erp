import { Link } from 'react-router-dom';
import { pickRecordLabel, type ErpRecord } from '@erp/kit/entity';
import type { DataTableColumn } from '@erp/components/DataTable';
import { StatusChip } from '@erp/components/CommerceBlocks';
import { num, text } from '../lib/customer360';
import {
  INVOICE_STATUSES,
  optionFor,
  ORDER_STATUSES,
  SALE_STATUSES,
  SUBSCRIPTION_STATUSES,
  TICKET_STATUSES,
} from '../lib/documentStatuses';
import { salesDocumentPath } from '../lib/format';
import { invoiceOwed } from '../lib/portal';
import { DateText } from './ListParts';

/**
 * The portal's tables: what a customer sees of their purchases, documents, and
 * tickets. Dates and figures sort the rows read (`PortalTable`).
 */

type Column = DataTableColumn<ErpRecord>;
/** Money in `currency`, or in the company currency without one. */
type Money = (value: number, currency?: string) => string;

const LINK = 'font-medium text-[var(--eh-ink)] hover:underline';

const reference = (key: string, header: string): Column => ({
  key,
  header,
  render: (r) => <span className="font-medium text-ink">{text(r[key]) || String(r.id)}</span>,
});

const documentLink = (key: string, header: string, page: string): Column => ({
  key,
  header,
  render: (r) => (
    <Link to={salesDocumentPath(page)(r)} className={LINK}>
      {text(r[key]) || String(r.id)}
    </Link>
  ),
});

const day = (key: string, header: string): Column => ({
  key,
  header,
  sortable: true,
  render: (r) => <DateText value={r[key]} />,
});

/** A figure; `own` writes it in the row's own currency (an invoice's `currency`). */
const amount = (key: string, header: string, money: Money, own = false): Column => ({
  key,
  header,
  align: 'right',
  sortable: true,
  render: (r) => (
    <span className="erp-num">{money(num(r[key]), own ? text(r['currency']) : undefined)}</span>
  ),
});

const status = (options: Parameters<typeof optionFor>[0]): Column => ({
  key: 'status',
  header: 'Status',
  render: (r) => <StatusChip option={optionFor(options, r['status'])} />,
});

export const purchaseColumns = (money: Money): readonly Column[] => [
  {
    key: 'invoice_number',
    header: 'Receipt',
    render: (r) => (
      <span className="font-medium text-ink">
        {text(r['invoice_number']) || text(r['sale_number']) || String(r.id)}
      </span>
    ),
  },
  day('sale_date', 'Date'),
  status(SALE_STATUSES),
  amount('total', 'Total', money, true),
];

export const orderColumns = (money: Money): readonly Column[] => [
  documentLink('order_number', 'Order', 'order'),
  day('order_date', 'Date'),
  status(ORDER_STATUSES),
  amount('total', 'Total', money, true),
];

export const invoiceColumns = (money: Money): readonly Column[] => [
  documentLink('invoice_number', 'Invoice', 'invoice'),
  day('invoice_date', 'Issued'),
  status(INVOICE_STATUSES),
  {
    key: 'balance_due',
    header: 'Balance due',
    align: 'right',
    sortable: true,
    render: (r) => <span className="erp-num">{money(invoiceOwed(r), text(r['currency']))}</span>,
  },
  amount('total', 'Total', money, true),
];

export const subscriptionColumns: readonly Column[] = [
  {
    key: 'plan',
    header: 'Subscription',
    render: (r) => (
      <span className="font-medium text-ink">
        {text(r['plan_name']) || text(r['subscription_number']) || pickRecordLabel(r)}
      </span>
    ),
  },
  status(SUBSCRIPTION_STATUSES),
  day('next_billing_date', 'Next renewal'),
];

export const ticketColumns: readonly Column[] = [
  reference('ticket_number', 'Ticket'),
  { key: 'subject', header: 'Subject', render: (r) => text(r['subject']) || '—' },
  status(TICKET_STATUSES),
  day('created_at', 'Opened'),
];
