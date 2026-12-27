import { notViewersOwn } from '@erp/kit/actionRules';
import { defineEntitySurface, type ErpActionInput, type ErpRecord } from '@erp/kit/entity';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { CONTRACT_TYPES, DOCUMENT_STATUS, DOCUMENT_TYPES } from '../lib/staffDocuments';
import { EMPLOYEE_REF } from '../lib/leaveFields';
import { NOTICE_DAYS_OPTIONS } from '../lib/formChoices';

/**
 * Employees' papers and contracts. Everyone on staff sees and adds their own;
 * whoever may check documents (`employeedocument:approve`) handles everybody's.
 * The scan or signed copy is a private file on the record.
 */

/** Decides the version that was on screen: one changed since is looked at again. */
const checking = (fn: string) => async (record: ErpRecord, input: ErpActionInput) => {
  await callErpFunction(fn, {
    id: String(record.id ?? ''),
    version: Number(record['version'] ?? 0),
    ...(input.reason ? { reason: input.reason } : {}),
  });
  invalidateErpResources('hr:staff-dates');
};

const NOT_YOUR_OWN = {
  ...notViewersOwn({ employees: ['employee_id'] }, 'Somebody else checks your documents'),
  whenFields: ['employee_id', 'version'],
};

export const employeeDocumentsSurface = defineEntitySurface({
  id: 'documents',
  entity: 'EmployeeDocument',
  title: 'Staff documents',
  noun: 'Staff document',
  description:
    'Identity papers, permits and certificates, and the day each runs out. Without the right to check documents you see only your own.',
  resource: 'employeedocument',
  titleField: 'doc_type',
  searchFields: ['title'],
  defaultSort: 'expires_on',
  statusTabs: ['pending', 'verified', 'rejected'],
  initialStatus: '',
  allowCreate: true,
  allowEdit: true,
  allowDelete: true,
  actions: [
    {
      id: 'verify',
      label: 'Mark as checked',
      from: ['pending', 'rejected'],
      permission: 'employeedocument:approve',
      confirm: 'You compared it with the original, and the details match.',
      run: checking('verifyEmployeeDocument'),
      done: 'Document checked',
      ...NOT_YOUR_OWN,
    },
    {
      id: 'reject',
      label: 'Send back',
      from: ['pending', 'verified'],
      permission: 'employeedocument:approve',
      danger: true,
      reason: { label: 'What is wrong (the employee reads this)', required: true },
      run: checking('rejectEmployeeDocument'),
      done: 'Sent back',
      ...NOT_YOUR_OWN,
    },
  ],
  loadPresets: () => import('../lib/hrPresets').then((m) => m.STAFF_DOCUMENT_PRESETS),
  fields: [
    { ...EMPLOYEE_REF, required: true, column: true },
    {
      key: 'doc_type',
      label: 'Document',
      type: 'enum',
      required: true,
      column: true,
      options: DOCUMENT_TYPES,
    },
    {
      key: 'title',
      label: 'Name',
      type: 'text',
      column: false,
      hint: 'Needed for “Other document”.',
      placeholder: 'Signed employment contract',
    },
    { key: 'id_number', label: 'Number', type: 'text', column: false, placeholder: 'A1234567' },
    { key: 'issued_on', label: 'Issued', type: 'date', column: false },
    {
      key: 'expires_on',
      label: 'Expires',
      type: 'date',
      column: true,
      hint: 'Leave it blank for one that does not run out. Reminders go out 60, 30 and 7 days before, and on the day.',
    },
    { key: 'status', label: 'Status', type: 'enum', column: true, options: DOCUMENT_STATUS },
    {
      key: 'notes',
      label: 'Notes',
      type: 'longtext',
      column: false,
      placeholder: 'Original seen by, and where the copy is kept.',
    },
    {
      key: 'rejection_reason',
      label: 'Sent back because',
      type: 'longtext',
      column: false,
      readOnly: true,
    },
    { key: 'verified_at', label: 'Checked at', type: 'datetime', column: false, readOnly: true },
  ],
});

export const employmentContractsSurface = defineEntitySurface({
  id: 'contracts',
  entity: 'EmploymentContract',
  title: 'Contracts',
  noun: 'Contract',
  description:
    'Employment contracts and the day each ends. Keep the signed copy with the contract. Without the right to handle staff documents you see only your own.',
  resource: 'employmentcontract',
  titleField: 'contract_type',
  defaultSort: '-starts_on',
  allowCreate: true,
  allowEdit: true,
  allowDelete: true,
  loadPresets: () => import('../lib/hrPresets').then((m) => m.EMPLOYMENT_CONTRACT_PRESETS),
  fields: [
    { ...EMPLOYEE_REF, required: true, column: true },
    {
      key: 'contract_type',
      label: 'Type',
      type: 'enum',
      required: true,
      column: true,
      defaultValue: 'permanent',
      options: CONTRACT_TYPES,
    },
    {
      key: 'reference',
      label: 'Reference',
      type: 'text',
      column: false,
      placeholder: 'EC-2026-018',
    },
    { key: 'starts_on', label: 'Starts', type: 'date', required: true, column: true },
    {
      key: 'ends_on',
      label: 'Ends',
      type: 'date',
      column: true,
      hint: 'Leave it blank for a contract with no end. To end one early, put the last day here.',
    },
    {
      key: 'notice_days',
      label: 'Notice (days)',
      type: 'number',
      column: false,
      suggestions: NOTICE_DAYS_OPTIONS,
    },
    {
      key: 'notes',
      label: 'Notes',
      type: 'longtext',
      column: false,
      placeholder: 'Working hours, place of work and anything agreed by hand.',
    },
  ],
});
