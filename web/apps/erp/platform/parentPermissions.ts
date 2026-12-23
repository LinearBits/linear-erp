import { canAccessPermission, type PermissionMap } from '@linearbits/sdk';
import '@erp/platform/rbacAliases';

/**
 * Mirrors `backend/internal/platform/entitypolicy/parent_permission_resources.go`:
 * sub-entities whose view check falls back to a parent resource on the server.
 */
export const PARENT_PERMISSION_RESOURCES: Readonly<Record<string, readonly string[]>> = {
  role: ['accesscontrol'],
  roletemplate: ['accesscontrol'],
  rolepermission: ['accesscontrol'],
  userrole: ['accesscontrol'],
  leaverequest: ['employee'],
  leavebalance: ['employee'],
  leavebalanceadjustment: ['employee'],
  leavetype: ['employee'],
  companyholiday: ['employee'],
  trainingmodule: ['employee'],
  timelog: ['employee'],
  salarycomponent: ['payrollrun'],
  employeesalarycomponent: ['payrollrun'],
  payrolltaxbracket: ['payrollrun'],
  payslipline: ['payrollrun'],
  payrollpayitem: ['payrollrun'],
  payrollleaveday: ['payrollrun'],
  payrollpaidday: ['payrollrun'],
  payrollliability: ['payrollrun'],
  payrollremittance: ['payrollrun'],
  taxpayment: ['taxreport'],
  openingbalance: ['journalentry'],
  payrollpayment: ['payrollrun'],
  employeeloan: ['payrollrun'],
  employeeloanentry: ['payrollrun'],
  budgetline: ['budget'],
  documentversion: ['document'],
  rfq: ['purchaseorder'],
  vendorquotation: ['purchaseorder'],
  purchaserequest: ['purchaseorder'],
  stockreservation: ['stocklevel'],
  productwarehousesetting: ['stocklevel'],
  cashtransactionreason: ['pos'],
  posmodifiergroup: ['pos'],
  posmodifieroption: ['pos'],
  poskitchenticket: ['pos'],
  poskitchenticketitem: ['pos'],
  cashierledger: ['pos', 'report'],
  fundtransfer: ['journalentry'],
  banksignoff: ['journalentry'],
  bankrule: ['journalentry'],
  withholdingtype: ['taxreport', 'tax'],
  transactionledger: ['report'],
  workflowexecution: ['workflow'],
  workflowtemplate: ['workflow'],
  decisiontable: ['workflow'],
  tenantworkflowtemplate: ['workflow'],
  tasktemplate: ['task'],
  templatepartial: ['template'],
  subscriptionplan: ['customersubscriptions'],
  webhookdeliveryqueue: ['systemsetting'],
  webhooklog: ['systemsetting'],
  companysettings: ['systemsetting'],
  userpreference: ['systemsetting'],
  sale: ['pos'],
  pricehistory: ['product'],
};

/** Whether `permissions` allows reading `entity` (either directly or via a parent resource). */
export function canViewEntityWithParents(permissions: PermissionMap, entity: string): boolean {
  if (canAccessPermission(permissions, `${entity}:view`)) return true;
  const key = entity.trim().toLowerCase().replace(/_/g, '');
  const parents = PARENT_PERMISSION_RESOURCES[key];
  return parents
    ? parents.some((parent) => canAccessPermission(permissions, `${parent}:view`))
    : false;
}
