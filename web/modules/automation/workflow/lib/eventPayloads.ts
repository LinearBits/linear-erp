import type { FieldKind, RecordField } from './recordFields';
import { fieldText, findField } from './recordFields';
import { MANUAL_EVENT, RECORD_TYPE_EVENTS, STATUS_CHANGE_EVENT } from './stepKinds';
import type { WorkflowNodeData } from './types';

/**
 * What the run an ERP event starts is about, and which fields it can read.
 * Most events carry the record as it is stored; ADDED_FIELDS names what some
 * tell besides. The ones in OWN_PAYLOADS carry a message of their own, so any
 * other field of the record is blank in the run.
 */

/** Mirrors the server's table (`workflow/types/event_entity.go`). */
const EVENT_RECORDS: Readonly<Record<string, string>> = {
  'order.created': 'PurchaseOrder',
  'stock.low': 'Product',
  'stock.updated': 'Product',
  'stock.adjusted': 'StockAdjustment',
  'pos.session.opened': 'CashierSession',
  'pos.session.closed': 'CashierSession',
  'pos.session.force_closed': 'CashierSession',
  'pos.session.variance_exceeded': 'CashierSession',
  'pos.cash.adjusted': 'CashMovement',
  'account.reconciled': 'Account',
};
const PREFIX_RECORDS: Readonly<Record<string, string>> = {
  customer: 'Customer',
  sale: 'Sale',
  sales_order: 'SalesOrder',
  quotation: 'Quotation',
  invoice: 'Invoice',
  bill: 'Invoice',
  credit_note: 'Invoice',
  payment: 'Payment',
  expense: 'Expense',
  product: 'Product',
  employee: 'Employee',
  leave: 'LeaveRequest',
  payroll_run: 'PayrollRun',
  payslip: 'Payslip',
  purchase_order: 'PurchaseOrder',
  rfq: 'RFQ',
  rma: 'RmaRequest',
  task: 'Task',
  journal: 'JournalEntry',
  fiscal_period: 'FiscalPeriod',
  budget: 'Budget',
  user: 'User',
  stock_adjustment: 'StockAdjustment',
  stock_transfer: 'StockTransfer',
  stock_count: 'StockCount',
  goods_receipt: 'GoodsReceipt',
  return: 'Return',
  vendor: 'Vendor',
  vendor_quotation: 'VendorQuotation',
  company: 'Company',
  gift_card: 'GiftCard',
  loyalty: 'LoyaltyAccount',
  promotion: 'Promotion',
  support_case: 'SupportCase',
  ticket: 'Ticket',
};

/** The record type an ERP event is about; empty for an event about none. */
export function recordTypeOfEvent(event: string): string {
  const name = event.trim().toLowerCase();
  if (Object.hasOwn(EVENT_RECORDS, name)) return EVENT_RECORDS[name]!;
  const prefix = name.split('.')[0] ?? '';
  return name.includes('.') && Object.hasOwn(PREFIX_RECORDS, prefix) ? PREFIX_RECORDS[prefix]! : '';
}

/** The record type the run of a workflow with this start reads; empty when it reads none or any. */
export function recordTypeOfStart(
  start: Pick<WorkflowNodeData, 'event' | 'entityType'> | undefined,
): string {
  const event = start?.event?.trim() ?? '';
  return RECORD_TYPE_EVENTS.has(event)
    ? (start?.entityType?.trim() ?? '')
    : recordTypeOfEvent(event);
}

export const OWN_PAYLOADS: Readonly<Record<string, string>> = {
  'account.reconciled': 'account_id reference amount statement_date',
  'approval.decided': 'record_type reference amount stage status reason',
  'approval.escalated': 'record_type reference amount stage status',
  'approval.reminded': 'record_type reference amount stage status',
  'approval.requested': 'record_type reference amount stage status',
  'auth.login.failed': 'email reason',
  'auth.login.succeeded': 'email role employee_id',
  'auth.logout': 'session_count',
  'auth.mfa.required': 'email',
  'auth.session.timeout': 'auth_user_id',
  'bill.approved':
    'id invoice_number invoice_type status supplier_id supplier_name supplier_invoice_ref currency invoice_date due_at total tax amount_paid balance_due goods_receipt_id',
  'bill.issued':
    'id invoice_number invoice_type status supplier_id supplier_name supplier_invoice_ref currency invoice_date due_at total tax amount_paid balance_due goods_receipt_id',
  'bill.paid':
    'id invoice_number invoice_type status supplier_id supplier_name supplier_invoice_ref currency invoice_date due_at total tax amount_paid balance_due goods_receipt_id',
  'budget.exceeded':
    'budget_id budget_line document_type budget_amount committed amount utilization period_start period_end',
  'budget.warning':
    'budget_id budget_line document_type budget_amount committed amount utilization period_start period_end',
  'company.provisioned': 'country currency sales_tax_name sales_tax_rate sales_tax_rate_chosen',
  'credit_note.issued':
    'id invoice_number invoice_type status customer_id customer_name currency invoice_date due_at total tax amount_paid balance_due credited_invoice_id',
  'customer.credit_limit_changed':
    'customer_id full_name credit_limit account_balance allow_credit',
  'customer.credit_limit_exceeded':
    'customer_id full_name credit_limit account_balance allow_credit',
  'gift_card.issued':
    'gift_card_id code currency status customer_id reference_type amount current_balance initial_balance issued_date expiry_date',
  'gift_card.redeemed':
    'gift_card_id code currency status customer_id reference_type amount current_balance initial_balance issued_date expiry_date',
  'invoice.became_overdue':
    'invoice_number invoice_type customer_id customer_name supplier_id currency amount balance_due due_date amount_text balance_due_text due_date_text',
  'invoice.created':
    'id invoice_number invoice_type status customer_id customer_name supplier_id supplier_name currency invoice_date due_at total tax amount_paid balance_due sales_order_id credited_invoice_id',
  'invoice.overdue':
    'invoice_number invoice_type customer_id customer_name supplier_id currency amount balance_due due_date amount_text balance_due_text due_date_text',
  'invoice.paid':
    'id invoice_number invoice_type status customer_id customer_name currency invoice_date due_at total tax amount_paid balance_due sales_order_id sale_id',
  'loyalty.tier_changed': 'loyalty_account_id customer_id previous_tier tier total_points',
  'payment.received':
    'id payment_number payment_type direction currency payment_method customer_id customer_name supplier_id supplier_name reference_type reference_number amount withholding_amount',
  'payment.sent':
    'id payment_number payment_type direction currency payment_method customer_id customer_name supplier_id supplier_name reference_type reference_number amount withholding_amount',
  'pos.cash.adjusted':
    'id register_id cashier_id cashier_name movement_type reason reference_type amount notes',
  'pos.session.closed':
    'session_number register_id cashier_id cashier_name status opening_balance expected_balance closing_balance variance drawer_uncounted total_sales total_refunds total_cash total_card total_transactions cash_in cash_out force_closed closed_by approved_by',
  'pos.session.force_closed':
    'register_id cashier_id closed_by approved_by close_reason expected_balance closing_balance variance drawer_uncounted',
  'pos.session.opened':
    'session_number register_id register_name cashier_id cashier_name opening_balance opened_at status notes',
  'pos.session.variance_exceeded':
    'session_number register_id cashier_id cashier_name approved_by expected_balance closing_balance variance abs_variance reason_threshold approval_threshold direction over_approval force_closed notes',
  'product.price_changed':
    'product_id variant_id name sku old_price new_price old_cost_price new_cost_price old_margin new_margin min_price',
  'return.completed':
    'return_id return_number sale_id invoice_number customer_id customer_name total subtotal tax restocking_fee payment_method_refunded return_date cashier_name register_id notes status',
  'sale.created':
    'sale_number invoice_number channel order_type status sale_date total subtotal tax discount net_amount tip_amount payment_method amount_received change_given currency customer_id customer_name employee_id cashier_name sales_rep_id register_id notes',
  'sale.discount.applied':
    'invoice_number discount discount_pct subtotal total over_limit approved_by employee_id register_id currency',
  'sale.voided':
    'sale_number invoice_number total currency status reason voided_at voided_by_id customer_id customer_name cashier_name register_id',
  'session.closed': 'auth_user_id revoked_by',
  'session.opened': 'auth_user_id employee_id role_type location',
  'stock.adjusted':
    'id number product_id product_name sku warehouse_id adjustment_type quantity reason',
  'stock.low':
    'product_id variant_id product_name sku warehouse_id quantity min_level suggested_quantity priority',
  'stock.updated':
    'product_id variant_id name warehouse_id movement_type quantity_change quantity_before quantity_after available_after reference_type',
  'support_case.sla_breached': 'number subject priority clock due_at escalation_role',
  'task.overdue': 'title due_date',
  'ticket.sla_breached': 'number subject priority clock due_at escalation_role',
  'transaction.voided': 'transaction_type reason',
  'user.created':
    'id full_name email role status employee_id customer_id employee_number position department_name mobile hire_date pos_only default_company_id',
  'user.status_changed':
    'id full_name email previous_status status employee_id customer_id employee_number position department_name mobile hire_date pos_only default_company_id',
  'workflow.run.completed': 'workflow_name status mode started_at ended_at duration_ms',
  'workflow.run.failed':
    'workflow_name status mode started_at ended_at duration_ms error failed_node_id error_code',
};

/** What an event tells besides the record it carries. */
const ADDED_FIELDS: Readonly<Record<string, string>> = {
  [STATUS_CHANGE_EVENT]: 'old_status',
  'budget.approved': 'approved_by old_status',
  'expense.approved': 'old_status',
  'expense.recorded': 'currency payment_method recorded_by',
  'expense.rejected': 'reason old_status',
  'expense.submitted': 'old_status',
  'fiscal_period.closed': 'old_status',
  'fiscal_period.locked': 'old_status',
  'fiscal_period.reopened': 'reason old_status',
  'goods_receipt.posted': 'total bill_id',
  'journal.posted': 'total old_status',
  'journal.reversed': 'total reversal_journal_id reversal_date reason',
  'leave.approved': 'employee_name leave_type_name',
  'leave.cancelled': 'employee_name leave_type_name',
  'leave.rejected': 'employee_name leave_type_name',
  'leave.requested': 'employee_name leave_type_name',
  'payroll_run.approved': 'journal_entry_id',
  'payroll_run.paid': 'journal_entry_id',
  'payroll_run.reversed': 'journal_entry_id reason',
  'payslip.finalized': 'journal_entry_id',
  'payslip.paid': 'journal_entry_id',
  'purchase_order.received': 'supplier_name goods_receipt_id old_status',
  'rfq.awarded': 'purchase_order_id',
  'stock_count.approved': 'variance_lines',
  'stock_count.submitted': 'lines variance_lines variance_value',
};

type Hint = readonly [kind: FieldKind, label?: string | undefined, record?: string | undefined];

const n = (label?: string): Hint => ['number', label];
const yes = (label?: string): Hint => ['yes_no', label];
const to = (target: string, label?: string): Hint => ['record', label, target];

/** Fields only an event has: what they hold, and their name where the stored one says too little. */
const EVENT_FIELDS: Readonly<Record<string, Hint>> = {
  abs_variance: n('Difference without its sign'),
  account_balance: n(),
  account_id: to('Account'),
  allow_credit: yes('Buys on credit'),
  amount: n(),
  amount_paid: n(),
  amount_received: n(),
  amount_text: ['text', 'Amount as text'],
  approval_threshold: n('Difference that needs an approval'),
  approved_by: to('User'),
  available_after: n('Available afterwards'),
  auth_user_id: to('User', 'User'),
  balance_due: n(),
  balance_due_text: ['text', 'Balance due as text'],
  budget_amount: n(),
  bill_id: to('Invoice', 'Supplier bill'),
  budget_id: to('Budget'),
  cash_in: n('Cash put in'),
  cash_out: n('Cash taken out'),
  cashier_id: to('Employee'),
  change_given: n(),
  clock: ['text', 'What is late'],
  closed_by: to('User'),
  committed: n('Spent and committed'),
  credit_limit: n(),
  credited_invoice_id: to('Invoice', 'Credited invoice'),
  current_balance: n(),
  customer_id: to('Customer'),
  default_company_id: to('Company', 'Company'),
  discount: n(),
  discount_pct: n('Discount in percent'),
  drawer_uncounted: yes('Drawer not counted'),
  // A moment, where a record's own due date is a day.
  due_date: ['datetime'],
  due_date_text: ['text', 'Due date as text'],
  duration_ms: n('Duration in milliseconds'),
  employee_id: to('Employee'),
  error: ['text', 'What went wrong'],
  failed_node_id: ['text', 'Step that failed (id)'],
  expected_balance: n(),
  closing_balance: n(),
  force_closed: yes(),
  gift_card_id: to('GiftCard'),
  goods_receipt_id: to('GoodsReceipt'),
  id: ['text', 'ID'],
  initial_balance: n(),
  journal_entry_id: to('JournalEntry'),
  lines: n('Number of lines'),
  loyalty_account_id: to('LoyaltyAccount'),
  min_level: n('Minimum in stock'),
  min_price: n('Lowest price'),
  net_amount: n('Total before tax'),
  new_cost_price: n(),
  new_margin: n('New margin in percent'),
  new_price: n(),
  new_status: ['text', 'New status'],
  old_cost_price: n('Previous cost price'),
  old_margin: n('Previous margin in percent'),
  old_price: n('Previous price'),
  old_status: ['text', 'Previous status'],
  over_approval: yes('Above the approval threshold'),
  over_limit: yes('Above the cashier’s limit'),
  opening_balance: n(),
  pos_only: yes('Signs in at the till only'),
  posted_by: to('User'),
  product_id: to('Product'),
  purchase_order_id: to('PurchaseOrder'),
  quantity: n(),
  quantity_after: n('Quantity afterwards'),
  quantity_before: n('Quantity before'),
  quantity_change: n('Quantity moved'),
  reason_threshold: n('Difference that needs a reason'),
  recorded_by: to('User'),
  register_id: ['text', 'Register'],
  restocking_fee: n(),
  return_id: to('Return'),
  revoked_by: to('User', 'Signed out by'),
  reversal_date: ['date', 'Reversed on'],
  reversal_journal_id: to('JournalEntry', 'Journal that reverses it'),
  role_type: ['text', 'Role'],
  sale_id: to('Sale'),
  sales_order_id: to('SalesOrder'),
  sales_rep_id: to('Employee'),
  sales_tax_rate: n('Sales tax in percent'),
  sales_tax_rate_chosen: yes('Somebody chose the sales tax'),
  session_count: n('Sessions that ended'),
  stage: n(),
  subtotal: n(),
  suggested_quantity: n('Quantity to order'),
  supplier_id: to('Vendor', 'Supplier'),
  tax: n(),
  tip_amount: n('Tip'),
  total: n(),
  total_amount: n('Total'),
  total_card: n('Paid by card'),
  total_cash: n('Paid in cash'),
  total_points: n('Points'),
  total_refunds: n('Refunds'),
  total_sales: n('Sales'),
  total_transactions: n('Number of sales'),
  utilization: n('Share of the budget used (1 is all of it)'),
  variance: n('Difference'),
  variance_lines: n('Lines with a difference'),
  variance_value: n('Value of the difference'),
  variant_id: to('ProductVariant'),
  voided_by_id: to('User'),
  warehouse_id: to('Warehouse'),
  withholding_amount: n('Tax withheld'),
};

/**
 * Columns a workflow is not offered: the server takes what proves who somebody
 * is and where money goes out of every event (`workflow/redact/event.go`), and
 * the rest is bookkeeping, or notes nobody else should read.
 */
const NOT_TOLD: ReadonlySet<string> = new Set([
  'admin_note',
  'badge_id',
  'bank_account',
  'bank_account_number',
  'card_number',
  'client_ip',
  'credential_id',
  'dedupe_key',
  'deposit_request_key',
  'event_key',
  'iban',
  'id_number',
  'idempotency_key',
  'internal_notes',
  'must_change_password',
  'password_last_changed',
  'raw_payload',
  'request_hash',
  'request_key',
  'session_id',
  'user_agent',
  'version',
]);

/** What the server takes out of an employee besides (`entitypolicy/employee_compensation.go`). */
const PAY_OF_EMPLOYEE: ReadonlySet<string> = new Set([
  'bank_name',
  'hourly_rate',
  'overtime_pay',
  'salary',
  'salary_type',
  'social_security_number',
  'tax_id',
]);

/** All that is told of an account, whatever changed on it (`auth/users/announce.go`). */
const ACCOUNT: ReadonlySet<string> = new Set([
  'customer_id',
  'default_company_id',
  'department_name',
  'email',
  'employee_id',
  'employee_number',
  'full_name',
  'hire_date',
  'id',
  'mobile',
  'pos_only',
  'position',
  'status',
]);

/** A status of another moment, which is one of the record's own. */
const OTHER_STATUS = /^(old|new|previous)_status$/;

function eventField(name: string, recordFields: readonly RecordField[]): RecordField {
  const [kind, label, target] = EVENT_FIELDS[name] ?? [
    /_at$/.test(name) ? 'datetime' : /_date$|^(period|start|end)_/.test(name) ? 'date' : 'text',
  ];
  const options = OTHER_STATUS.test(name) && findField(recordFields, 'status')?.options;
  return {
    name,
    label: label ?? fieldText(name),
    kind,
    ...(target ? { record: target } : {}),
    ...(options ? { options } : {}),
  };
}

/** Whether runs of this event carry the event's own fields, and only those. */
export const hasOwnPayload = (event: string): boolean => Object.hasOwn(OWN_PAYLOADS, event.trim());

/** Whether this event tells something its record does not hold, besides the status before a move. */
export const tellsMoreThanRecord = (event: string): boolean =>
  hasOwnPayload(event) ||
  (event.trim() !== STATUS_CHANGE_EVENT && Object.hasOwn(ADDED_FIELDS, event.trim()));

const toldOf = (recordType: string, fields: readonly RecordField[]): readonly RecordField[] =>
  fields.filter(
    ({ name }) =>
      !NOT_TOLD.has(name) &&
      !(recordType === 'Employee' && PAY_OF_EMPLOYEE.has(name)) &&
      (recordType !== 'User' || ACCOUNT.has(name)),
  );

/**
 * A comment, a note or a file says itself which kind of record it is about. In
 * an event `entity_type` is the kind of the record that changed, so the
 * record's own column stands under another name there.
 */
const asTold = (fields: readonly RecordField[]): readonly RecordField[] =>
  fields.map((field) =>
    field.name === 'entity_type'
      ? { ...field, name: 'about_type', label: 'About what kind of record' }
      : field,
  );

/** The fields a run started by `start` can read, given its record type's fields. */
export function startFields(
  start: Pick<WorkflowNodeData, 'event' | 'entityType'> | undefined,
  recordFields: readonly RecordField[],
): readonly RecordField[] {
  const event = start?.event?.trim() ?? '';
  const named = (names: string) =>
    names.split(' ').map((name) => findField(recordFields, name) ?? eventField(name, recordFields));
  if (hasOwnPayload(event)) return named(OWN_PAYLOADS[event]!);
  const own =
    event && event !== MANUAL_EVENT
      ? asTold(toldOf(recordTypeOfStart(start), recordFields))
      : recordFields;
  if (own.length === 0 || !Object.hasOwn(ADDED_FIELDS, event)) return own;
  return [
    ...own,
    ...named(ADDED_FIELDS[event]!).filter(({ name }) => !findField(recordFields, name)),
  ];
}
