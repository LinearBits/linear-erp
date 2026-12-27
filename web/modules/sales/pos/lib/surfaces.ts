import { defineEntitySurface, type ErpFieldOption } from '@erp/kit/entity';
import { callForRecord } from '@erp/components/entityActions';
import { notViewersOwn } from '@erp/kit/actionRules';
import { forceCloseTill } from './posApi';
import { ORDER_TYPES } from './tableService';

/**
 * linear-erp `domains/pos` back office: sessions, sales, cash movements, and
 * the rest are written only by the POS functions, so their screens are
 * read-only with lifecycle actions. The catalog rows (registers, cash reasons,
 * receipt templates, terminal configs) are in `catalogSurfaces.ts`.
 */

const SESSION_STATUS: readonly ErpFieldOption[] = [
  { value: 'open', label: 'Open', tone: 'good' },
  { value: 'closed', label: 'Closed', tone: 'neutral' },
  { value: 'force_closed', label: 'Force closed', tone: 'warn' },
];

const SALE_STATUS: readonly ErpFieldOption[] = [
  { value: 'completed', label: 'Completed', tone: 'good' },
  { value: 'pending', label: 'Pending', tone: 'warn' },
  { value: 'cancelled', label: 'Cancelled', tone: 'bad' },
  { value: 'voided', label: 'Voided', tone: 'neutral' },
  { value: 'refunded', label: 'Refunded', tone: 'accent' },
  { value: 'partially_refunded', label: 'Partly refunded', tone: 'accent' },
];

const TENDERS: readonly ErpFieldOption[] = [
  { value: 'cash', label: 'Cash' },
  { value: 'card', label: 'Card' },
  { value: 'split', label: 'Split' },
  { value: 'account_credit', label: 'On account' },
  { value: 'store_credit', label: 'Store credit' },
  { value: 'mobile_payment', label: 'Mobile wallet' },
  { value: 'bank_transfer', label: 'Bank transfer' },
  { value: 'check', label: 'Check' },
  { value: 'credit', label: 'Credit' },
];

const ORDER_TYPE_OPTIONS: readonly ErpFieldOption[] = ORDER_TYPES.map((type) => ({ ...type }));

const MOVEMENT_TYPES: readonly ErpFieldOption[] = [
  { value: 'cash_in', label: 'Paid in', tone: 'good' },
  { value: 'drop', label: 'Paid out', tone: 'warn' },
  { value: 'pay_in', label: 'Customer payment', tone: 'good' },
  { value: 'refund', label: 'Refund', tone: 'warn' },
  { value: 'expense', label: 'Expense', tone: 'warn' },
  { value: 'tip_payout', label: 'Tip payout', tone: 'warn' },
  { value: 'commission_payout', label: 'Commission payout', tone: 'warn' },
  { value: 'overage', label: 'Over at close', tone: 'accent' },
  { value: 'shortage', label: 'Short at close', tone: 'bad' },
];

export const sessionsSurface = defineEntitySurface({
  id: 'sessions',
  entity: 'CashierSession',
  title: 'Cashier sessions',
  noun: 'Session',
  description:
    'Every shift on a till, with its takings and cash difference. Close an open till from Open tills.',
  resource: 'cashier_sessions',
  titleField: 'session_number',
  defaultSort: '-opened_at',
  searchFields: ['session_number', 'register_name', 'cashier_name'],
  statusTabs: ['open', 'closed', 'force_closed'],
  actions: [
    {
      id: 'force-close',
      label: 'Force close',
      from: ['open'],
      danger: true,
      permission: 'cashier_sessions:edit',
      confirm:
        'Ends the shift without a drawer count. A manager or supervisor may force close; the reason is kept on the session.',
      reason: { label: 'Why is this till force closed?', required: true },
      run: (record, { reason }) => forceCloseTill(String(record.id ?? ''), reason ?? ''),
      done: 'Session force closed',
      ...notViewersOwn(
        { employees: ['cashier_id'] },
        "You can't force close your own till. Close it with a drawer count",
      ),
    },
  ],
  fields: [
    { key: 'session_number', label: 'Session', type: 'text', column: true },
    { key: 'register_name', label: 'Register', type: 'text', column: true },
    { key: 'cashier_name', label: 'Cashier', type: 'text', column: true },
    { key: 'opened_at', label: 'Opened', type: 'datetime', column: true },
    { key: 'total_sales', label: 'Sales', type: 'money', column: true },
    { key: 'variance', label: 'Difference', type: 'money', column: true },
    { key: 'status', label: 'Status', type: 'enum', column: true, options: SESSION_STATUS },
    { key: 'closed_at', label: 'Closed', type: 'datetime', column: false },
    { key: 'opening_balance', label: 'Opening cash', type: 'money', column: false },
    { key: 'expected_balance', label: 'Expected cash', type: 'money', column: false },
    { key: 'closing_balance', label: 'Counted cash', type: 'money', column: false },
    { key: 'total_cash', label: 'Cash takings', type: 'money', column: false },
    { key: 'total_card', label: 'Card takings', type: 'money', column: false },
    { key: 'total_mobile', label: 'Mobile takings', type: 'money', column: false },
    { key: 'total_other', label: 'Other takings', type: 'money', column: false },
    { key: 'total_refunds', label: 'Refunds', type: 'money', column: false },
    { key: 'total_transactions', label: 'Sales count', type: 'integer', column: false },
    { key: 'cash_in', label: 'Paid in', type: 'money', column: false },
    { key: 'cash_out', label: 'Paid out', type: 'money', column: false },
    { key: 'closed_by_name', label: 'Closed by', type: 'text', column: false },
    { key: 'notes', label: 'Notes', type: 'longtext', column: false },
  ],
});

export const salesSurface = defineEntitySurface({
  id: 'sales',
  entity: 'Sale',
  title: 'Sales',
  noun: 'Sale',
  description: 'Every sale rung up on a till. A completed sale with no returns can be voided.',
  resource: 'sales',
  titleField: 'sale_number',
  defaultSort: '-sale_date',
  searchFields: ['sale_number', 'invoice_number', 'customer_name', 'cashier_name'],
  statusTabs: ['completed', 'voided', 'refunded', 'partially_refunded'],
  actions: [
    {
      id: 'void',
      label: 'Void',
      from: ['completed'],
      danger: true,
      permission: 'sale:void',
      confirm:
        'Reverses the sale: stock goes back, its journal is reversed, and the till’s takings drop. A sale with returns cannot be voided.',
      reason: { label: 'Why is this sale voided?', required: true },
      run: callForRecord('processVoidTransaction', { idKey: 'sale_id' }),
      done: 'Sale voided',
    },
  ],
  fields: [
    { key: 'sale_number', label: 'Sale', type: 'text', column: true },
    { key: 'sale_date', label: 'Date', type: 'datetime', column: true },
    { key: 'customer_name', label: 'Customer', type: 'text', column: true },
    { key: 'cashier_name', label: 'Cashier', type: 'text', column: true },
    { key: 'payment_method', label: 'Paid by', type: 'enum', column: true, options: TENDERS },
    { key: 'total', label: 'Total', type: 'money', column: true },
    { key: 'status', label: 'Status', type: 'enum', column: true, options: SALE_STATUS },
    { key: 'invoice_number', label: 'Invoice', type: 'text', column: false },
    {
      key: 'order_type',
      label: 'Order type',
      type: 'enum',
      column: false,
      options: ORDER_TYPE_OPTIONS,
    },
    { key: 'sales_rep_id', label: 'Sold by', type: 'ref', refEntity: 'Employee', column: false },
    { key: 'register_id', label: 'Register', type: 'ref', refEntity: 'Register', column: false },
    { key: 'subtotal', label: 'Subtotal', type: 'money', column: false },
    { key: 'discount', label: 'Discount', type: 'money', column: false },
    { key: 'tax', label: 'Tax', type: 'money', column: false },
    { key: 'amount_received', label: 'Received', type: 'money', column: false },
    { key: 'change_given', label: 'Change', type: 'money', column: false },
    { key: 'currency', label: 'Currency', type: 'text', column: false },
    { key: 'void_reason', label: 'Void reason', type: 'text', column: false },
    { key: 'voided_at', label: 'Voided at', type: 'datetime', column: false },
    { key: 'notes', label: 'Notes', type: 'longtext', column: false },
  ],
});

export const cashMovementsSurface = defineEntitySurface({
  id: 'cash-movements',
  entity: 'CashMovement',
  title: 'Cash movements',
  noun: 'Cash movement',
  description:
    'Cash in and out of each drawer besides sales: floats, drops, refunds, and the difference counted at close. Record a pay-in or pay-out from Open tills.',
  resource: 'cash_movements',
  titleField: 'reason',
  defaultSort: '-created_at',
  searchFields: ['reason', 'cashier_name', 'notes'],
  fields: [
    { key: 'created_at', label: 'When', type: 'datetime', column: true },
    { key: 'movement_type', label: 'Type', type: 'enum', column: true, options: MOVEMENT_TYPES },
    { key: 'amount', label: 'Amount', type: 'money', column: true },
    { key: 'reason', label: 'Reason', type: 'text', column: true },
    { key: 'register_id', label: 'Register', type: 'ref', refEntity: 'Register', column: true },
    { key: 'cashier_name', label: 'Cashier', type: 'text', column: true },
    {
      key: 'session_id',
      label: 'Session',
      type: 'ref',
      refEntity: 'CashierSession',
      column: false,
    },
    { key: 'reference_type', label: 'For', type: 'text', column: false },
    { key: 'notes', label: 'Notes', type: 'longtext', column: false },
  ],
});

export const parkedOrdersSurface = defineEntitySurface({
  id: 'parked-orders',
  entity: 'ParkedOrder',
  title: 'Parked orders',
  noun: 'Parked order',
  description: 'Carts held on the server so any register can recall and complete the sale.',
  resource: 'parkedorder',
  titleField: 'name',
  defaultSort: '-created_at',
  searchFields: ['name', 'notes'],
  statusTabs: ['parked', 'retrieved', 'voided'],
  allowDelete: true,
  fields: [
    { key: 'name', label: 'Label', type: 'text', column: true },
    { key: 'register_id', label: 'Register', type: 'ref', refEntity: 'Register', column: true },
    { key: 'total', label: 'Total', type: 'money', column: true },
    {
      key: 'status',
      label: 'Status',
      type: 'enum',
      column: true,
      options: [
        { value: 'parked', label: 'Parked', tone: 'accent' },
        { value: 'retrieved', label: 'Retrieved', tone: 'good' },
        { value: 'voided', label: 'Voided', tone: 'neutral' },
      ],
    },
    { key: 'parked_at', label: 'Parked at', type: 'datetime', column: true },
    { key: 'retrieved_at', label: 'Recalled at', type: 'datetime', column: false },
    { key: 'expires_at', label: 'Expires at', type: 'datetime', column: false },
    { key: 'notes', label: 'Notes', type: 'longtext', column: false },
  ],
});

export const cashierLedgerSurface = defineEntitySurface({
  id: 'cashier-ledger',
  entity: 'CashierLedger',
  title: 'Cashier ledger',
  noun: 'Ledger entry',
  description: 'Running drawer balance audit trail across cashier shifts, sales, and adjustments.',
  resource: 'pos',
  titleField: 'reference_number',
  defaultSort: '-transaction_date',
  searchFields: ['reference_number', 'cashier_name', 'customer_name', 'notes'],
  fields: [
    { key: 'transaction_date', label: 'Date', type: 'datetime', column: true },
    { key: 'transaction_type', label: 'Type', type: 'text', column: true },
    { key: 'cashier_name', label: 'Cashier', type: 'text', column: true },
    { key: 'payment_method', label: 'Tender', type: 'enum', column: true, options: TENDERS },
    { key: 'amount', label: 'Amount', type: 'money', column: true },
    { key: 'balance_after', label: 'Balance after', type: 'money', column: true },
    { key: 'reference_number', label: 'Reference', type: 'text', column: false },
    { key: 'balance_before', label: 'Balance before', type: 'money', column: false },
    {
      key: 'session_id',
      label: 'Session',
      type: 'ref',
      refEntity: 'CashierSession',
      column: false,
    },
    { key: 'notes', label: 'Notes', type: 'longtext', column: false },
  ],
});

export const saleItemsSurface = defineEntitySurface({
  id: 'sale-items',
  entity: 'SaleItem',
  title: 'Sale line items',
  noun: 'Sale line',
  description: 'Granular line-level sales ledger for audit, margin, and discount verification.',
  resource: 'sales',
  titleField: 'item_name',
  defaultSort: '-created_at',
  searchFields: ['item_name'],
  backendModules: ['sales'],
  fields: [
    { key: 'item_name', label: 'Item', type: 'text', column: true },
    { key: 'sale_id', label: 'Sale', type: 'ref', refEntity: 'Sale', column: true },
    { key: 'quantity', label: 'Qty', type: 'number', column: true },
    { key: 'unit_price', label: 'Unit price', type: 'money', column: true },
    { key: 'discount_total', label: 'Discount', type: 'money', column: true },
    { key: 'tax_total', label: 'Tax', type: 'money', column: true },
    { key: 'line_total', label: 'Line total', type: 'money', column: true },
    { key: 'created_at', label: 'Sold at', type: 'datetime', column: false },
  ],
});

export const salePromotionClaimsSurface = defineEntitySurface({
  id: 'promotion-claims',
  entity: 'SalePromotionClaim',
  title: 'Promotion claims',
  noun: 'Promotion claim',
  description: 'Promotions claimed on POS sales and whether they were later released by a void.',
  resource: 'promotions',
  titleField: 'id',
  defaultSort: '-created_at',
  backendModules: ['promotions'],
  fields: [
    { key: 'sale_id', label: 'Sale', type: 'ref', refEntity: 'Sale', column: true },
    { key: 'promotion_id', label: 'Promotion', type: 'ref', refEntity: 'Promotion', column: true },
    { key: 'customer_id', label: 'Customer', type: 'ref', refEntity: 'Customer', column: true },
    { key: 'released', label: 'Released', type: 'boolean', column: true },
    { key: 'created_at', label: 'Claimed at', type: 'datetime', column: true },
    { key: 'released_at', label: 'Released at', type: 'datetime', column: false },
  ],
});
