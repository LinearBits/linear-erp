import { callErpFunction } from '@erp-platform/api/client';
import {
  readCustomFields,
  type CustomFieldType,
  type ErpCustomField,
} from '@erp-platform/api/customFields';

/** The records a company can add fields of its own to. */
export const OWN_FIELD_RECORDS: readonly { readonly entity: string; readonly label: string }[] = [
  { entity: 'Customer', label: 'Customers' },
  { entity: 'Vendor', label: 'Suppliers' },
  { entity: 'Product', label: 'Products' },
  { entity: 'Employee', label: 'Employees' },
  { entity: 'SalesOrder', label: 'Sales orders' },
  { entity: 'Quotation', label: 'Quotations' },
  { entity: 'SalesDelivery', label: 'Deliveries' },
  { entity: 'Return', label: 'Returns' },
  { entity: 'RmaRequest', label: 'Return requests (RMA)' },
  { entity: 'PurchaseOrder', label: 'Purchase orders' },
  { entity: 'PurchaseRequest', label: 'Purchase requests' },
  { entity: 'Invoice', label: 'Invoices, credit notes and bills' },
  { entity: 'Payment', label: 'Payments' },
  { entity: 'Expense', label: 'Expenses' },
  { entity: 'JournalEntry', label: 'Journal entries' },
  { entity: 'LeaveRequest', label: 'Leave requests' },
  { entity: 'Project', label: 'Projects' },
  { entity: 'FixedAsset', label: 'Fixed assets' },
];

export const OWN_FIELD_TYPES: readonly {
  readonly value: CustomFieldType;
  readonly label: string;
}[] = [
  { value: 'text', label: 'Text' },
  { value: 'number', label: 'Number' },
  { value: 'date', label: 'Date' },
  { value: 'yes_no', label: 'Yes or no' },
  { value: 'choice', label: 'One from a list' },
];

export const ownFieldTypeLabel = (type: CustomFieldType) =>
  OWN_FIELD_TYPES.find((option) => option.value === type)?.label ?? type;

export async function loadOwnFields(signal?: AbortSignal): Promise<readonly ErpCustomField[]> {
  const answer = await callErpFunction<{ fields?: unknown }>(
    'listCustomFields',
    { include_retired: true },
    signal,
  );
  return readCustomFields(answer?.fields);
}

export interface OwnFieldDraft {
  readonly label: string;
  readonly type: CustomFieldType;
  /** One choice a line. */
  readonly options: string;
  readonly help: string;
  readonly required: boolean;
  readonly inList: boolean;
  readonly allCompanies: boolean;
}

export function ownFieldDraft(field: ErpCustomField | null): OwnFieldDraft {
  return {
    label: field?.label ?? '',
    type: field?.type ?? 'text',
    options: field?.options.join('\n') ?? '',
    help: field?.help ?? '',
    required: field?.required ?? false,
    inList: field?.in_list ?? false,
    allCompanies: field ? field.company_id === '' : false,
  };
}

function choicesOf(draft: OwnFieldDraft): string[] {
  return draft.type === 'choice'
    ? draft.options
        .split('\n')
        .map((option) => option.trim().replace(/\s+/g, ' '))
        .filter(Boolean)
    : [];
}

export function choiceError(draft: OwnFieldDraft): string | undefined {
  if (draft.type !== 'choice') return undefined;
  const options = choicesOf(draft);
  if (options.length < 1 || options.length > 100) return 'Enter between 1 and 100 choices.';
  const seen = new Set<string>();
  for (const option of options) {
    if ([...option].length > 100) return 'Keep each choice within 100 characters.';
    const key = option.toLowerCase();
    if (seen.has(key)) return `“${option}” is listed twice.`;
    seen.add(key);
  }
  return undefined;
}

/** What `saveCustomField` is sent: a new field of `entity`, or a change to `field`. */
export function ownFieldRequest(
  draft: OwnFieldDraft,
  entity: string,
  field: ErpCustomField | null,
): Record<string, unknown> {
  return {
    ...(field ? { id: field.id } : { entity, type: draft.type, all_companies: draft.allCompanies }),
    label: draft.label.trim(),
    options: choicesOf(draft),
    help: draft.help.trim(),
    required: draft.required,
    in_list: draft.inList,
  };
}

/** The ids of `fields` with the one at `index` moved a place up (-1) or down (1). */
export function movedIds(
  fields: readonly ErpCustomField[],
  index: number,
  by: -1 | 1,
): readonly string[] {
  const ids = fields.map((field) => field.id);
  const [moved] = ids.splice(index, 1);
  if (moved !== undefined) ids.splice(index + by, 0, moved);
  return ids;
}
