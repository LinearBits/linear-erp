import {
  AwardIcon,
  ClipboardListIcon,
  FileQuestionIcon,
  RefreshCcwIcon,
  ShoppingBasketIcon,
  TruckIcon,
} from 'lucide-react';
import { callForRecord, saveStatus } from '@erp/components/entityActions';
import { defineEntitySurface, type ErpRecord } from '@erp/kit/entity';
import { ISO_CURRENCY_OPTIONS, COUNTRY_OPTIONS } from '@erp/kit/formDefaults';
import { defineModule } from '@linearbits/sdk';
import { callErpFunction } from '@erp-platform/api/client';
import { refreshPurchasing } from './lib/refresh';
import {
  PAYMENT_TERMS,
  QUOTE_STATUSES,
  RFQ_STATUSES,
  VENDOR_STATUSES,
  VENDOR_TAX_TREATMENTS,
} from './lib/options';
import type { OrderStep } from './lib/procurement';
import { requestsSurface } from './surfaces/requestsSurface';
import { supplierContractsSurface } from './surfaces/supplierContractsSurface';
import { supplierPricesSurface } from './surfaces/supplierPricesSurface';

const BANK_HINT = 'Shown to and changed by people with supplier bank rights only.';

/** `approvePurchaseOrder` runs every order step, named by `action`. */
function orderStep(action: OrderStep) {
  return async (record: ErpRecord) => {
    await callErpFunction('approvePurchaseOrder', { purchase_order_id: record.id, action });
    refreshPurchasing();
  };
}

function rfqStatus(next: string) {
  const save = saveStatus('RFQ', next);
  return async (record: ErpRecord) => {
    await save(record);
    refreshPurchasing();
  };
}

const OPEN_RFQ = ['draft', 'sent'];

/**
 * Purchasing (linear-erp `/inventory/purchasing/*`, `/inventory/vendor-contracts`
 * and `/purchasing/rfqs`). The landing page is the procurement hub (RFQ →
 * quote → order → receipt, with the open orders as a board); each supplier
 * has its own scorecard (`suppliers/:id`) and each RFQ a side-by-side quote
 * comparison where quotes are logged and awarded (`rfqs/:id`). The scorecards
 * page ranks every supplier on delivery, price and quality. Reorder
 * suggestions move stock between warehouses first, then turn what is still low
 * into draft purchase orders. Anyone asks for goods with a purchase request,
 * which a buyer turns into orders (`request?id=`).
 * Buyers can also enter an order directly and submit it for approval. A
 * supplier's price list fills in the prices of new orders and suggestions.
 */
export default defineModule({
  id: 'purchasing',
  suite: 'supply',
  title: 'Purchasing',
  description: 'Suppliers and their contracts, purchase orders, and requests for quotation.',
  icon: TruckIcon,
  category: 'Finance',
  order: 20,
  backendModules: ['purchasing', 'vendors'],
  pages: [
    {
      path: '',
      title: 'Purchasing',
      permission: 'purchaseorder:view',
      icon: ClipboardListIcon,
      load: () => import('./pages/ProcurementHubPage'),
    },
    {
      path: 'new-order',
      title: 'New purchase order',
      permission: 'purchaseorder:create',
      nav: false,
      icon: ClipboardListIcon,
      load: () => import('./pages/NewPurchaseOrderPage'),
    },
    {
      path: 'order',
      title: 'Purchase order',
      permission: 'purchaseorder:view',
      nav: false,
      icon: ClipboardListIcon,
      load: () => import('./pages/PurchaseOrderPage'),
    },
    {
      path: 'reorder',
      title: 'Reorder suggestions',
      permission: 'purchaseorder:create',
      icon: RefreshCcwIcon,
      backendModules: ['inventory'],
      load: () => import('./pages/ReorderPage'),
    },
    {
      path: 'new-request',
      title: 'New purchase request',
      permission: 'purchaserequest:create',
      nav: false,
      icon: ShoppingBasketIcon,
      load: () => import('./pages/NewRequestPage'),
    },
    {
      path: 'request',
      title: 'Purchase request',
      permission: 'purchaserequest:view',
      nav: false,
      icon: ShoppingBasketIcon,
      load: () => import('./pages/RequestPage'),
    },
    {
      path: 'scorecards',
      title: 'Supplier scorecards',
      permission: 'purchaseorder:view',
      icon: AwardIcon,
      backendModules: ['reports'],
      load: () => import('./pages/VendorScorecardsPage'),
    },
    {
      path: 'new-rfq',
      title: 'New request for quotation',
      permission: 'rfq:create',
      nav: false,
      icon: FileQuestionIcon,
      load: () => import('./pages/NewRfqPage'),
    },
    {
      path: 'rfqs/:id',
      title: 'Compare quotes',
      permission: 'rfq:view',
      nav: false,
      icon: FileQuestionIcon,
      load: () => import('./pages/RfqComparePage'),
    },
    {
      path: 'suppliers/:id',
      title: 'Supplier',
      permission: 'vendor:view',
      nav: false,
      icon: TruckIcon,
      load: () => import('./pages/SupplierOverviewPage'),
    },
  ],
  entities: [
    defineEntitySurface({
      id: 'suppliers',
      entity: 'Vendor',
      title: 'Suppliers',
      noun: 'Supplier',
      description: 'Who you buy from, on what terms, and what you owe them.',
      resource: 'vendor',
      titleField: 'name',
      recordPage: 'suppliers/:id',
      defaultSort: 'name',
      searchFields: ['name', 'vendor_code', 'contact_name', 'email', 'phone', 'tax_id'],
      statusTabs: ['active', 'pending', 'draft', 'inactive', 'suspended'],
      allowCreate: true,
      allowEdit: true,
      actions: [
        {
          id: 'activate',
          label: 'Activate',
          from: ['inactive', 'pending', 'draft', 'suspended'],
          run: callForRecord('activateVendor'),
          done: 'Supplier activated',
        },
        {
          id: 'suspend',
          label: 'Suspend',
          from: ['active'],
          danger: true,
          confirm: 'The supplier stays suspended until it is activated again.',
          run: callForRecord('suspendVendor'),
          done: 'Supplier suspended',
        },
      ],
      loadPresets: () => import('./lib/supplierPresets').then((m) => m.SUPPLIER_PRESETS),
      fields: [
        {
          key: 'name',
          label: 'Supplier',
          type: 'text',
          required: true,
          column: true,
          placeholder: 'North Valley Foods',
        },
        {
          key: 'vendor_code',
          label: 'Code',
          type: 'text',
          column: true,
          hint: 'A short code of your own; supplier lists can be searched by it.',
          placeholder: 'NVF',
        },
        {
          key: 'contact_name',
          label: 'Contact',
          type: 'text',
          column: true,
          placeholder: 'Omar Reyes',
        },
        {
          key: 'phone',
          label: 'Phone',
          type: 'phone',
          column: true,
          placeholder: '+1 555 010 0142',
        },
        {
          key: 'payment_terms',
          label: 'Terms',
          type: 'enum',
          column: true,
          defaultValue: 'net_30',
          options: PAYMENT_TERMS,
        },
        // The balance is kept in the company's base currency, not the supplier's.
        {
          key: 'current_balance',
          label: 'Owed',
          type: 'money',
          column: true,
          readOnly: true,
          currencyField: 'base_currency',
        },
        {
          key: 'status',
          label: 'Status',
          type: 'enum',
          column: true,
          readOnly: true,
          options: VENDOR_STATUSES,
        },
        {
          key: 'email',
          label: 'Email',
          type: 'email',
          column: false,
          placeholder: 'orders@example.com',
        },
        {
          key: 'currency',
          label: 'Currency',
          type: 'text',
          column: false,
          defaultFrom: 'companyCurrency',
          suggestions: ISO_CURRENCY_OPTIONS,
          placeholder: 'USD',
          hint: 'The currency they quote and bill in. Leave empty to use the company currency.',
        },
        {
          key: 'tax_id',
          label: 'Tax number',
          type: 'text',
          column: false,
          hint: 'Their VAT or tax registration number. Printed on purchase orders.',
          placeholder: '123-456-789',
        },
        {
          key: 'tax_treatment',
          label: 'Tax',
          type: 'enum',
          column: false,
          defaultValue: 'standard',
          options: VENDOR_TAX_TREATMENTS,
          hint: 'No tax is added to the orders and bills of an exempt or unregistered supplier.',
        },
        {
          key: 'withholding_type_id',
          label: 'Withholding tax',
          type: 'ref',
          refEntity: 'WithholdingType',
          refFilter: { applies_to: 'supplier', is_active: true },
          column: false,
          hint: 'The tax you keep back when you pay them. Leave empty for none.',
        },
        {
          key: 'registration_number',
          label: 'Registration number',
          type: 'text',
          column: false,
          hint: 'Their commercial or company registration.',
          placeholder: 'CR-88214',
        },
        {
          key: 'address',
          label: 'Address',
          type: 'text',
          column: false,
          placeholder: '4 Harbor Road, unit 7',
        },
        { key: 'city', label: 'City', type: 'text', column: false, placeholder: 'Springfield' },
        {
          key: 'country',
          label: 'Country',
          type: 'text',
          column: false,
          placeholder: 'Germany',
          suggestions: COUNTRY_OPTIONS,
        },
        {
          key: 'bank_name',
          label: 'Bank',
          type: 'text',
          column: false,
          hint: BANK_HINT,
          placeholder: 'First National Bank',
        },
        {
          key: 'bank_account_number',
          label: 'Bank account number',
          type: 'text',
          column: false,
          hint: BANK_HINT,
          placeholder: '0012 3456 7890',
        },
        {
          key: 'iban',
          label: 'IBAN',
          type: 'text',
          column: false,
          hint: BANK_HINT,
          placeholder: 'DE89 3704 0044 0532 0130 00',
        },
        {
          key: 'swift',
          label: 'SWIFT code',
          type: 'text',
          column: false,
          hint: BANK_HINT,
          placeholder: 'ABCDDEFF',
        },
        {
          key: 'description',
          label: 'Notes',
          type: 'longtext',
          column: false,
          placeholder: 'Order days, minimum order and who to call when something is late.',
        },
      ],
    }),
    defineEntitySurface({
      id: 'orders',
      entity: 'PurchaseOrder',
      title: 'Purchase orders',
      noun: 'Purchase order',
      description: 'Orders placed with suppliers, from draft through approval to received.',
      resource: 'purchaseorder',
      titleField: 'order_number',
      recordPage: 'order',
      createPage: 'new-order',
      defaultSort: '-issued_at',
      searchFields: ['order_number', 'notes'],
      statusTabs: ['draft', 'submitted', 'approved', 'sent', 'partially_received', 'received'],
      initialStatus: '',
      actions: [
        // A submitted order waits on its approval request: its approvers
        // approve or reject it in Approvals, and the server refuses a
        // decision made here, so neither is offered on a submitted order.
        {
          id: 'submit',
          label: 'Submit for approval',
          from: ['draft', 'rejected'],
          run: orderStep('submit'),
          done: 'Purchase order submitted. If somebody has to approve it, it waits in Approvals.',
        },
        {
          id: 'approve',
          label: 'Approve',
          from: ['draft'],
          permission: 'purchaseorder:approve',
          confirm:
            'Approves the order and charges it to its budget. When the routing or your budget rule asks for another approver, it is sent to them instead.',
          run: orderStep('approve'),
          done: 'Purchase order approved or sent for approval',
        },
        {
          id: 'send',
          label: 'Mark sent',
          from: ['approved'],
          run: orderStep('send'),
          done: 'Purchase order marked sent',
        },
        {
          id: 'close',
          label: 'Close short',
          from: ['partially_received'],
          permission: 'purchaseorder:approve',
          confirm: 'Closes the order with the goods received so far; the rest is not expected.',
          run: orderStep('close'),
          done: 'Purchase order closed',
        },
        {
          id: 'cancel',
          label: 'Cancel order',
          from: ['draft', 'submitted', 'rejected'],
          danger: true,
          confirm: 'A cancelled order cannot be reopened.',
          run: orderStep('cancel'),
          done: 'Purchase order cancelled',
        },
        {
          id: 'cancel-approved',
          label: 'Cancel order',
          from: ['approved', 'sent'],
          permission: 'purchaseorder:approve',
          danger: true,
          confirm: 'A cancelled order cannot be reopened.',
          run: orderStep('cancel'),
          done: 'Purchase order cancelled',
        },
      ],
      fields: [
        { key: 'order_number', label: 'Order', type: 'text', column: true },
        { key: 'supplier_id', label: 'Supplier', type: 'ref', refEntity: 'Vendor', column: true },
        { key: 'issued_at', label: 'Issued', type: 'date', column: true },
        { key: 'expected_at', label: 'Expected', type: 'date', column: true },
        { key: 'total', label: 'Total', type: 'money', column: true },
        {
          key: 'status',
          label: 'Status',
          type: 'enum',
          column: true,
          options: [
            { value: 'draft', label: 'Draft' },
            { value: 'submitted', label: 'Waiting for approval', tone: 'warn' },
            { value: 'approved', label: 'Approved', tone: 'accent' },
            { value: 'rejected', label: 'Rejected', tone: 'bad' },
            { value: 'sent', label: 'Sent', tone: 'accent' },
            { value: 'partially_received', label: 'Partially received', tone: 'warn' },
            { value: 'received', label: 'Received', tone: 'good' },
            { value: 'closed', label: 'Closed' },
            { value: 'cancelled', label: 'Cancelled', tone: 'bad' },
          ],
        },
        {
          key: 'warehouse_id',
          label: 'For warehouse',
          type: 'ref',
          refEntity: 'Warehouse',
          column: false,
        },
        { key: 'currency', label: 'Currency', type: 'text', column: false },
        { key: 'subtotal', label: 'Subtotal', type: 'money', column: false },
        { key: 'tax_total', label: 'Tax', type: 'money', column: false },
        { key: 'discount_total', label: 'Discount', type: 'money', column: false },
        {
          key: 'payment_terms',
          label: 'Terms',
          type: 'enum',
          column: false,
          options: PAYMENT_TERMS,
        },
        { key: 'approved_at', label: 'Approved at', type: 'datetime', column: false },
        { key: 'received_at', label: 'Received at', type: 'datetime', column: false },
        { key: 'rejection_reason', label: 'Rejection reason', type: 'text', column: false },
        { key: 'notes', label: 'Notes', type: 'longtext', column: false },
      ],
    }),
    supplierContractsSurface,
    supplierPricesSurface,
    requestsSurface,
    defineEntitySurface({
      id: 'rfqs',
      entity: 'RFQ',
      title: 'Requests for quotation',
      noun: 'RFQ',
      description:
        'Price requests sent to suppliers, with their lines. Award one from the quotations it received.',
      resource: 'rfq',
      titleField: 'title',
      recordPage: 'rfqs/:id',
      createPage: 'new-rfq',
      defaultSort: '-created_at',
      searchFields: ['rfq_number', 'title'],
      allowEdit: true,
      statusTabs: ['draft', 'sent', 'awarded'],
      initialStatus: '',
      actions: [
        {
          id: 'send',
          label: 'Mark sent',
          from: ['draft'],
          run: rfqStatus('sent'),
          done: 'RFQ marked sent',
        },
        {
          id: 'cancel',
          label: 'Cancel RFQ',
          from: ['draft', 'sent'],
          danger: true,
          confirm: 'A cancelled RFQ cannot be awarded.',
          run: rfqStatus('cancelled'),
          done: 'RFQ cancelled',
        },
      ],
      fields: [
        { key: 'rfq_number', label: 'RFQ', type: 'text', column: true, readOnly: true },
        {
          key: 'title',
          label: 'Title',
          type: 'text',
          required: true,
          column: true,
          editableIn: OPEN_RFQ,
        },
        {
          key: 'due_date',
          label: 'Responses due',
          type: 'date',
          column: true,
          editableIn: OPEN_RFQ,
        },
        {
          key: 'status',
          label: 'Status',
          type: 'enum',
          column: true,
          readOnly: true,
          options: RFQ_STATUSES,
        },
        {
          key: 'description',
          label: 'Description',
          type: 'longtext',
          column: false,
          editableIn: OPEN_RFQ,
        },
        { key: 'created_at', label: 'Created', type: 'datetime', column: false, readOnly: true },
      ],
    }),
    defineEntitySurface({
      id: 'quotations',
      entity: 'VendorQuotation',
      title: 'Supplier quotations',
      noun: 'Supplier quotation',
      description: 'The quotes suppliers sent back for an RFQ, and which one was awarded.',
      resource: 'vendorquotation',
      titleField: 'quote_number',
      defaultSort: '-created_at',
      searchFields: ['quote_number', 'supplier_name'],
      statusTabs: ['received', 'awarded', 'rejected'],
      actions: [
        {
          id: 'award',
          label: 'Award',
          from: ['received'],
          permission: 'rfq:edit',
          confirm:
            'Awards the RFQ to this quotation, marks the others not chosen, and raises a draft purchase order for the supplier.',
          run: async (record) => {
            await callErpFunction('awardRfq', {
              rfq_id: record['rfq_id'],
              quotation_id: record.id,
            });
            refreshPurchasing();
          },
          done: 'RFQ awarded; a draft purchase order was raised',
        },
      ],
      fields: [
        { key: 'quote_number', label: 'Quote', type: 'text', column: true },
        { key: 'rfq_id', label: 'RFQ', type: 'ref', refEntity: 'RFQ', column: true },
        { key: 'supplier_name', label: 'Supplier', type: 'text', column: true },
        { key: 'total_amount', label: 'Total', type: 'money', column: true },
        { key: 'lead_time_days', label: 'Lead time (days)', type: 'integer', column: true },
        { key: 'valid_until', label: 'Valid until', type: 'date', column: true },
        {
          key: 'status',
          label: 'Status',
          type: 'enum',
          column: true,
          options: QUOTE_STATUSES,
        },
        {
          key: 'supplier_id',
          label: 'Supplier record',
          type: 'ref',
          refEntity: 'Vendor',
          column: false,
        },
        { key: 'currency', label: 'Currency', type: 'text', column: false },
        { key: 'notes', label: 'Notes', type: 'longtext', column: false },
      ],
    }),
  ],
});
