import { callForRecord, saveStatus } from '@erp/components/entityActions';
import {
  allGates,
  notAwaitingApproval,
  notAwaitingOthersApproval,
  notSelfApproved,
  pendingApprovalOf,
  type ActionGate,
} from '@erp/kit/actionRules';
import { defineEntitySurface, type ErpFieldOption } from '@erp/kit/entity';
import {
  CANCELLABLE_PAYMENT_TYPES,
  EXPENSE_CATEGORIES,
  FINANCE_PAYMENT_TYPES,
  PAYMENT_METHODS,
  PAYMENT_TYPES,
  VOIDABLE_PAYMENT_TYPES,
} from './paymentOptions';
import { heldForApproval } from './lib/approvalHold';
import { decideExpense } from './lib/expenseDecision';
import { EXPENSE_PRESETS } from './lib/expensePresets';

const PAYMENT_EDITABLE = ['pending'];

/** Offered on payments of these types only: the server refuses the others. */
function paymentTypeIn(types: ReadonlySet<string>, reason: string): ActionGate {
  return {
    when: (record) => types.has(String(record['payment_type'] ?? '')),
    whenFields: ['payment_type'],
    unavailableReason: reason,
  };
}

/**
 * Finance records receipts and supplier payments (`Record payment` page) and
 * refunds of a credit balance (from the customer or supplier); till sales,
 * return refunds and gift cards record their own. A payment starts pending or
 * completed; a pending one is completed or abandoned here, and a completed
 * receipt, supplier payment or refund is voided, reversing its journal.
 */
export const paymentsSurface = defineEntitySurface({
  id: 'payments',
  entity: 'Payment',
  title: 'Payments',
  noun: 'Payment',
  description: 'Money received and paid out, with the invoice or sale each payment was for.',
  resource: 'payment',
  titleField: 'payment_number',
  defaultSort: '-paid_at',
  searchFields: ['payment_number', 'reference_number', 'customer_name', 'supplier_name'],
  allowEdit: true,
  allowDelete: true,
  deletableIn: ['pending', 'failed', 'cancelled'],
  statusTabs: ['pending', 'completed'],
  initialStatus: '',
  actions: [
    {
      id: 'complete',
      label: 'Mark completed',
      from: ['pending'],
      confirm: 'Posts the payment to the ledger and applies it to its invoice.',
      // A supplier payment a chain covers stays pending and goes to its approvers.
      run: heldForApproval(
        saveStatus('Payment', 'completed'),
        (saved) => saved['status'] === 'pending',
      ),
      done: 'Payment completed',
      // A refund, or a supplier payment an approval chain holds, is completed by its approvers.
      ...allGates(
        paymentTypeIn(
          FINANCE_PAYMENT_TYPES,
          'Only receipts and supplier payments are completed here',
        ),
        notAwaitingApproval(),
      ),
    },
    {
      id: 'cancel',
      label: 'Cancel',
      from: ['pending'],
      danger: true,
      run: saveStatus('Payment', 'cancelled'),
      done: 'Payment cancelled',
      ...paymentTypeIn(
        CANCELLABLE_PAYMENT_TYPES,
        'A pending till refund is settled from its sale or return',
      ),
    },
    {
      id: 'void',
      label: 'Void',
      from: ['completed'],
      danger: true,
      confirm:
        'Reverses the payment’s journal and its invoice allocations. Voiding a refund of credit puts the credit back on the account; voiding an account settlement or store credit deposit reverses its statement entry, credit and till pay-in.',
      reason: { label: 'Why is it being voided?' },
      run: callForRecord('voidPaymentAccounting', { idKey: 'payment_id', reasonKey: 'reason' }),
      done: 'Payment voided',
      ...paymentTypeIn(
        VOIDABLE_PAYMENT_TYPES,
        'Till sales, return refunds and gift cards are voided from their sale, return or card',
      ),
    },
  ],
  fields: [
    { key: 'payment_number', label: 'Payment', type: 'text', column: true, readOnly: true },
    {
      key: 'paid_at',
      label: 'Date',
      type: 'datetime',
      required: true,
      column: true,
      editableIn: PAYMENT_EDITABLE,
    },
    {
      key: 'payment_type',
      label: 'Type',
      type: 'enum',
      column: true,
      readOnly: true,
      options: PAYMENT_TYPES,
    },
    {
      key: 'payment_method',
      label: 'Method',
      type: 'enum',
      column: true,
      defaultValue: 'cash',
      editableIn: PAYMENT_EDITABLE,
      options: PAYMENT_METHODS,
    },
    {
      key: 'amount',
      label: 'Amount',
      type: 'money',
      required: true,
      column: true,
      editableIn: PAYMENT_EDITABLE,
    },
    {
      key: 'status',
      label: 'Status',
      type: 'enum',
      column: true,
      readOnly: true,
      options: [
        { value: 'pending', label: 'Pending', tone: 'warn' },
        { value: 'completed', label: 'Completed', tone: 'good' },
        { value: 'failed', label: 'Failed', tone: 'bad', selectable: false },
        { value: 'cancelled', label: 'Cancelled', selectable: false },
        { value: 'refunded', label: 'Refunded', tone: 'accent', selectable: false },
        { value: 'voided', label: 'Voided', tone: 'bad', selectable: false },
      ],
    },
    {
      key: 'reference_number',
      label: 'Reference',
      type: 'text',
      column: true,
      editableIn: PAYMENT_EDITABLE,
    },
    {
      key: 'payment_account_id',
      label: 'Paid from or into',
      type: 'ref',
      refEntity: 'Account',
      column: false,
      editableIn: PAYMENT_EDITABLE,
      hint: 'A cash, bank, safe, card clearing or company card account. Blank uses the usual account for the method.',
    },
    {
      key: 'direction',
      label: 'Direction',
      type: 'enum',
      column: false,
      readOnly: true,
      options: [
        { value: 'in', label: 'Money in', tone: 'good' },
        { value: 'out', label: 'Money out', tone: 'warn' },
      ],
    },
    {
      key: 'customer_id',
      label: 'Customer',
      type: 'ref',
      refEntity: 'Customer',
      column: false,
      editableIn: PAYMENT_EDITABLE,
    },
    {
      key: 'supplier_id',
      label: 'Supplier',
      type: 'ref',
      refEntity: 'Vendor',
      column: false,
      editableIn: PAYMENT_EDITABLE,
    },
    {
      key: 'reference_id',
      label: 'Invoice or bill',
      type: 'ref',
      refEntity: 'Invoice',
      column: false,
      readOnly: true,
    },
    { key: 'customer_name', label: 'Customer name', type: 'text', column: false, readOnly: true },
    { key: 'supplier_name', label: 'Supplier name', type: 'text', column: false, readOnly: true },
    { key: 'currency', label: 'Currency', type: 'text', column: false, readOnly: true },
    { key: 'void_reason', label: 'Void reason', type: 'text', column: false, readOnly: true },
  ],
});

/** Money moved between the company's own accounts, recorded on the `Transfer money` page. */
export const transfersSurface = defineEntitySurface({
  id: 'transfers',
  entity: 'FundTransfer',
  title: 'Transfers',
  noun: 'Transfer',
  createPage: 'transfer-money',
  description:
    'Money moved between your own accounts: cash taken to the bank, one bank to another, card payouts and company cards paid off.',
  resource: 'fundtransfer',
  titleField: 'transfer_number',
  defaultSort: '-transfer_date',
  searchFields: ['transfer_number', 'reference'],
  statusTabs: ['posted', 'voided'],
  initialStatus: '',
  actions: [
    {
      id: 'void',
      label: 'Void',
      from: ['posted'],
      danger: true,
      confirm:
        'Puts the money back in the account it left with a reversing journal. The transfer stays in the list as voided.',
      reason: { label: 'Why is it being voided?' },
      run: callForRecord('voidFundTransfer', { idKey: 'transfer_id', reasonKey: 'reason' }),
      done: 'Transfer voided',
    },
  ],
  fields: [
    { key: 'transfer_number', label: 'Transfer', type: 'text', column: true, readOnly: true },
    { key: 'transfer_date', label: 'Date', type: 'date', column: true, readOnly: true },
    {
      key: 'from_account_id',
      label: 'From',
      type: 'ref',
      refEntity: 'Account',
      column: true,
      readOnly: true,
    },
    {
      key: 'to_account_id',
      label: 'To',
      type: 'ref',
      refEntity: 'Account',
      column: true,
      readOnly: true,
    },
    { key: 'amount', label: 'Amount', type: 'money', column: true, readOnly: true },
    { key: 'fee_amount', label: 'Fee', type: 'money', column: true, readOnly: true },
    {
      key: 'status',
      label: 'Status',
      type: 'enum',
      column: true,
      readOnly: true,
      options: [
        { value: 'posted', label: 'Posted', tone: 'good' },
        { value: 'voided', label: 'Voided', tone: 'bad' },
      ],
    },
    {
      key: 'kind',
      label: 'Kind',
      type: 'enum',
      column: false,
      readOnly: true,
      options: [
        { value: 'transfer', label: 'Transfer' },
        { value: 'card_settlement', label: 'Card payout', tone: 'accent' },
      ],
    },
    {
      key: 'received_amount',
      label: 'Arrived',
      type: 'money',
      currencyField: 'received_currency',
      column: false,
      readOnly: true,
    },
    {
      key: 'fee_account_id',
      label: 'Fee posted to',
      type: 'ref',
      refEntity: 'Account',
      column: false,
      readOnly: true,
    },
    { key: 'reference', label: 'Reference', type: 'text', column: true, readOnly: true },
    { key: 'notes', label: 'Notes', type: 'longtext', column: false, readOnly: true },
    {
      key: 'journal_id',
      label: 'Journal',
      type: 'ref',
      refEntity: 'JournalEntry',
      column: false,
      readOnly: true,
    },
    {
      key: 'void_journal_id',
      label: 'Void journal',
      type: 'ref',
      refEntity: 'JournalEntry',
      column: false,
      readOnly: true,
    },
    { key: 'void_reason', label: 'Void reason', type: 'text', column: false, readOnly: true },
  ],
});

const INVOICE_STATUSES: readonly ErpFieldOption[] = [
  { value: 'draft', label: 'Draft' },
  { value: 'sent', label: 'Issued', tone: 'accent' },
  { value: 'partially_paid', label: 'Partially paid', tone: 'warn' },
  { value: 'paid', label: 'Paid', tone: 'good' },
  { value: 'overdue', label: 'Overdue', tone: 'bad' },
  { value: 'voided', label: 'Voided', tone: 'bad' },
  { value: 'cancelled', label: 'Cancelled' },
];

/**
 * A supplier bill is an Invoice with `invoice_type: purchase`. New opens the
 * bill entry page, which reads an uploaded bill or starts an empty form; the
 * bill is saved there as a draft with its lines.
 */
export const billsSurface = defineEntitySurface({
  id: 'bills',
  entity: 'Invoice',
  title: 'Supplier bills',
  noun: 'Bill',
  createPage: 'read-bill',
  description:
    'What is owed to suppliers: their bills and what is still open on each. Pay them under Payments.',
  resource: 'invoice',
  titleField: 'invoice_number',
  defaultSort: '-invoice_date',
  searchFields: ['invoice_number', 'supplier_name', 'supplier_invoice_ref'],
  baseFilter: { invoice_type: 'purchase' },
  statusTabs: ['draft', 'sent', 'partially_paid', 'paid'],
  initialStatus: '',
  // Issuing and cancelling are status saves the server journals, as for a
  // customer invoice; payments set the rest.
  actions: [
    {
      id: 'issue',
      label: 'Issue',
      from: ['draft'],
      confirm:
        'Issuing numbers the bill and adds its total to what is owed to the supplier. A bill an approval chain covers goes to its approvers first. It cannot go back to draft.',
      // A bill a chain covers stays a draft and goes to its approvers.
      run: heldForApproval(saveStatus('Invoice', 'sent'), (saved) => saved['status'] === 'draft'),
      done: 'Bill issued',
      // A bill sent to its approval chain stays a draft until they issue it.
      ...notAwaitingApproval(),
    },
    {
      id: 'cancel',
      label: 'Cancel',
      from: ['draft', 'sent'],
      danger: true,
      confirm: 'A cancelled bill cannot be reopened.',
      run: saveStatus('Invoice', 'cancelled'),
      done: 'Bill cancelled',
    },
  ],
  fields: [
    { key: 'invoice_number', label: 'Bill', type: 'text', column: true },
    { key: 'supplier_name', label: 'Supplier', type: 'text', column: true },
    { key: 'invoice_date', label: 'Date', type: 'date', column: true },
    { key: 'due_at', label: 'Due', type: 'date', column: true },
    { key: 'total', label: 'Total', type: 'money', column: true },
    { key: 'balance_due', label: 'Open', type: 'money', column: true },
    { key: 'status', label: 'Status', type: 'enum', column: true, options: INVOICE_STATUSES },
    {
      key: 'supplier_id',
      label: 'Supplier record',
      type: 'ref',
      refEntity: 'Vendor',
      column: false,
    },
    { key: 'supplier_invoice_ref', label: 'Supplier’s reference', type: 'text', column: false },
    { key: 'amount_paid', label: 'Paid', type: 'money', column: false },
    { key: 'tax', label: 'Tax', type: 'money', column: false },
    { key: 'payment_terms', label: 'Terms', type: 'text', column: false },
    { key: 'currency', label: 'Currency', type: 'text', column: false },
    { key: 'notes', label: 'Notes', type: 'longtext', column: false },
  ],
});

/** Whose expense it is: who it is paid back to, and who filed it. */
const EXPENSE_OWNER = { users: ['created_by_id'], employees: ['paid_by'] };

/**
 * An expense is saved as a draft, then submitted, decided, and paid from the
 * company's bank account with the finance functions. Approving it accrues it.
 */
export const expensesSurface = defineEntitySurface({
  id: 'expenses',
  entity: 'Expense',
  title: 'Expenses',
  noun: 'Expense',
  description: 'Company spending, salaries and running costs, from draft to paid.',
  resource: 'expense',
  titleField: 'description',
  defaultSort: '-expense_date',
  searchFields: ['description', 'category'],
  allowCreate: true,
  allowEdit: true,
  statusTabs: ['draft', 'pending', 'approved', 'paid'],
  initialStatus: '',
  presets: EXPENSE_PRESETS,
  actions: [
    {
      id: 'submit',
      label: 'Submit for approval',
      from: ['draft', 'rejected'],
      run: callForRecord('submitExpenseForApproval', { idKey: 'expense_id' }),
      done: 'Expense submitted',
    },
    {
      id: 'approve',
      label: 'Approve',
      from: ['pending'],
      permission: 'expense:approve',
      confirm: 'Approving books the expense to the ledger as owed until it is paid.',
      run: (record) =>
        decideExpense(String(record.id), 'approved', undefined, pendingApprovalOf(record)),
      done: 'Expense approved',
      ...allGates(
        notSelfApproved(
          "You can't approve an expense that is yours or that you filed",
          EXPENSE_OWNER,
        ),
        notAwaitingOthersApproval(),
      ),
    },
    {
      id: 'reject',
      label: 'Reject',
      from: ['pending'],
      permission: 'expense:approve',
      danger: true,
      reason: { label: 'Why is it rejected?', required: true },
      run: (record, input) =>
        decideExpense(String(record.id), 'rejected', input.reason, pendingApprovalOf(record)),
      done: 'Expense rejected',
      ...allGates(
        notSelfApproved(
          "You can't reject an expense that is yours or that you filed",
          EXPENSE_OWNER,
        ),
        notAwaitingOthersApproval(),
      ),
    },
    {
      id: 'pay',
      label: 'Mark paid',
      from: ['approved'],
      permission: 'expense:approve',
      confirm: 'Pays the expense today from the company’s bank account.',
      run: callForRecord('reimburseExpense', { idKey: 'expense_id' }),
      done: 'Expense paid',
      ...notSelfApproved("You can't pay an expense that is yours or that you filed", EXPENSE_OWNER),
    },
    {
      id: 'cancel',
      label: 'Cancel',
      from: ['draft', 'pending', 'rejected'],
      danger: true,
      confirm: 'A cancelled expense cannot be submitted again.',
      run: callForRecord('cancelExpense', { idKey: 'expense_id' }),
      done: 'Expense cancelled',
    },
    {
      id: 'cancel-booked',
      label: 'Cancel',
      from: ['approved', 'paid'],
      permission: 'expense:approve',
      danger: true,
      confirm:
        'Reverses the expense’s accrual, and its payment if it was paid. An expense paid from a till drawer puts the cash back into that drawer, while its session is open.',
      run: callForRecord('cancelExpense', { idKey: 'expense_id' }),
      done: 'Expense cancelled and its journals reversed',
    },
  ],
  fields: [
    {
      key: 'description',
      label: 'Description',
      type: 'text',
      column: true,
      placeholder: 'What was it for?',
    },
    {
      key: 'category',
      label: 'Category',
      type: 'enum',
      required: true,
      column: true,
      defaultValue: 'supplies',
      hint: 'Each category books to its expense account (Settings, Finance).',
      options: EXPENSE_CATEGORIES,
    },
    {
      key: 'amount',
      label: 'Amount',
      type: 'money',
      required: true,
      column: true,
      editableIn: ['draft', 'rejected'],
    },
    {
      key: 'expense_date',
      label: 'Date',
      type: 'date',
      required: true,
      column: true,
      defaultFrom: 'today',
    },
    {
      key: 'status',
      label: 'Status',
      type: 'enum',
      column: true,
      readOnly: true,
      options: [
        { value: 'draft', label: 'Draft' },
        { value: 'pending', label: 'Waiting for approval', tone: 'warn', selectable: false },
        { value: 'approved', label: 'Approved', tone: 'accent', selectable: false },
        { value: 'rejected', label: 'Rejected', tone: 'bad', selectable: false },
        { value: 'paid', label: 'Paid', tone: 'good', selectable: false },
        { value: 'cancelled', label: 'Cancelled', selectable: false },
      ],
    },
    {
      key: 'paid_by',
      label: 'Paid by',
      type: 'ref',
      refEntity: 'Employee',
      column: false,
      editableIn: ['draft', 'rejected'],
    },
    { key: 'paid_at', label: 'Paid at', type: 'datetime', column: false, readOnly: true },
    {
      key: 'rejection_reason',
      label: 'Rejection reason',
      type: 'text',
      column: false,
      readOnly: true,
    },
  ],
});
