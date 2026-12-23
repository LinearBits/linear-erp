import { RBAC_ACTION_ALIASES, RBAC_RESOURCE_ALIASES } from '@linearbits/sdk';
import '@erp/platform/rbacAliases';
import { humanize } from '@erp/kit/entity';

/** Areas whose code does not read as the name the screens give them. */
const AREA_LABELS: Readonly<Record<string, string>> = {
  b2bcontracts: 'Business contracts',
  b2btiers: 'Business price tiers',
  batch: 'Batches',
  budgetline: 'Budget lines',
  companyholiday: 'Company holidays',
  couponredemption: 'Coupon uses',
  currency: 'Currencies',
  customerinteraction: 'Customer contact history',
  fundtransfer: 'Transfers between accounts',
  leavebalance: 'Leave balances',
  leavetype: 'Leave types',
  loyaltyreward: 'Loyalty rewards',
  openingbalance: 'Opening balances',
  posmodifiergroup: 'Modifier groups',
  posmodifieroption: 'Modifiers',
  pricehistory: 'Price history',
  productwarehousesetting: 'Reorder levels by branch',
  recurringinvoice: 'Repeating invoices',
  saleitem: 'Sale lines',
  stockcountitem: 'Stock count lines',
  stockreservation: 'Reserved stock',
  stocktransferitem: 'Stock transfer lines',
  subscriptionplan: 'Subscription plans',
  taxpayment: 'Tax payments',
  timelog: 'Clock-in records',
  transactionledger: 'Ledger lines',
  vendoritem: 'Supplier prices',
  withholdingtype: 'Withholding tax rates',
  accesscontrol: 'Access control',
  accountspayable: 'Bills to pay',
  accountsreceivable: 'Money owed to you',
  approvalworkflow: 'Approvals',
  auditlog: 'Activity log',
  cashiersession: 'Till sessions',
  cashmovement: 'Cash in and out',
  customfield: 'Your own fields',
  employeecompensation: 'Pay',
  employeedocument: 'Staff documents',
  employmentcontract: 'Employment contracts',
  endofdayreport: 'End of day',
  customercampaign: 'Email campaigns',
  customerenquiry: 'Enquiries',
  importhistory: 'Imports',
  journalentry: 'Journal entries',
  knowledgebase: 'Knowledge base',
  module: 'Apps',
  pos: 'Point of sale',
  posconfiguration: 'Till settings',
  purchaserequest: 'Purchase requests',
  rfq: 'Requests for quotation',
  rmaitems: 'Return request items',
  rmarequests: 'Return requests',
  sale: 'Sales',
  systemsetting: 'Settings',
  tenant: 'Workspace',
  tenantmodule: 'Apps switched on',
  unitofmeasure: 'Units of measure',
  user: 'People',
  userrole: 'Role assignments',
  usersession: 'Sign-in sessions',
  vendor: 'Suppliers',
  vendorcontracts: 'Supplier contracts',
  vendorquotation: 'Supplier quotations',
  workflow: 'Automations',
  workflowlogic: 'Automation rules',
};

/** Areas the server checks by a name of their own, which no alias spells. */
const OWN_NAME_AREAS: Readonly<Record<string, string>> = {
  cashtransactionreason: 'Cash reasons',
  companysettings: 'Company settings',
  customertransaction: 'Customer accounts',
  fiscalperiod: 'Fiscal periods',
  giftcardledgers: 'Gift card history',
  inventory_reports: 'Stock reports',
  invitation: 'Invitations',
  loyalty: 'Loyalty',
  parkedorder: 'Parked sales',
  pos_reconciliation: 'Till reconciliation',
  privacyrequest: 'Privacy requests',
  taxrule: 'Tax rules',
  tips_reports: 'Tip reports',
  webhook: 'Webhooks',
};

export function canonicalArea(resource: string): string {
  const key = resource.trim().toLowerCase();
  return RBAC_RESOURCE_ALIASES[key] ?? key;
}

export function canonicalAction(action: string): string {
  const key = action.trim().toLowerCase();
  return RBAC_ACTION_ALIASES[key] ?? key;
}

const plurals = (code: string) => [`${code}s`, `${code}es`, code.replace(/y$/, 'ies')];

/** The plural an alias spells out in words: `stock_counts` for `stockcount`. */
function spelledOut(area: string): string {
  let best = area;
  for (const [alias, canon] of Object.entries(RBAC_RESOURCE_ALIASES)) {
    if (canon !== area) continue;
    const joined = alias.replaceAll('_', '');
    if (plurals(area).includes(joined)) {
      if (alias.includes('_')) return alias;
      best = alias;
    } else if (joined === area && alias.includes('_') && best === area) {
      best = alias;
    }
  }
  return best;
}

/** What people call a permission's area. */
export function resourceLabel(resource: string): string {
  if (resource === '*') return 'Everything';
  const area = canonicalArea(resource);
  return AREA_LABELS[area] ?? OWN_NAME_AREAS[area] ?? humanize(spelledOut(area));
}

export interface PermissionArea {
  readonly value: string;
  readonly label: string;
}

/** Every area a role can be given, and `also` (areas a role already names), by label. */
export function permissionAreas(also: readonly string[] = []): readonly PermissionArea[] {
  const values = new Set([
    ...Object.values(RBAC_RESOURCE_ALIASES),
    ...Object.keys(OWN_NAME_AREAS),
    ...also.map(canonicalArea),
  ]);
  values.delete('*');
  return [...values]
    .map((value) => ({ value, label: resourceLabel(value) }))
    .sort((a, b) => a.label.localeCompare(b.label));
}

const ACTION_LABELS: Readonly<Record<string, string>> = {
  '*': 'Everything',
  admin: 'Everything',
  all: 'Everything',
  view: 'View',
  create: 'Create',
  edit: 'Edit',
  delete: 'Delete',
  approve: 'Approve',
  export: 'Export',
  import: 'Import',
  manage: 'Manage',
  void: 'Void',
  receive: 'Receive',
  publish: 'Publish or send',
};

export function actionLabel(action: string): string {
  return ACTION_LABELS[action] ?? humanize(action);
}

/** The actions the role editor offers on every area. */
export const EDITABLE_ACTIONS = [
  'view',
  'create',
  'edit',
  'delete',
  'approve',
  'export',
  'manage',
] as const;
