import {
  defineEntitySurface,
  type EntityAction,
  type EntityActionInput,
  type EntityDynamicDefault,
  type EntityField,
  type EntityFieldOption,
  type EntityFormPreset,
  type EntityRecord,
  type EntityRefAutoSelect,
  type EntityStarterTemplate,
  type EntitySurface,
  type ModuleTone,
} from '@linearbits/sdk';
import { fieldDayOf } from './days';
import { formatDate, formatDateTime, formatMoney } from './format';
import { resolveDynamicDefault, type ErpFormDefaultContext } from './formDefaults';
import {
  checkRows,
  parseRowsDraft,
  rowsDraftText,
  rowsFromValue,
  rowsSpec,
  visibleRowFields,
} from './rows';

/**
 * Generic entity surfaces: the ERP's `defineEntityCrudSchema` pages, restated as
 * plain data. One surface = one table page with search, paging, a detail sheet,
 * and (when allowed) create / edit / delete against `/api/v1/entities/<Entity>`.
 */

export {
  defineEntitySurface,
  type EntityField,
  type EntityFieldOption,
  type EntityRecord,
  type EntitySurface,
};

export type ErpActionInput = EntityActionInput;
export type ErpDynamicDefault = EntityDynamicDefault;
export type ErpEntityAction = EntityAction;
export type ErpEntityField = EntityField;
export type ErpEntitySurface = EntitySurface;
export type ErpFieldOption = EntityFieldOption;
export type ErpFormPreset = EntityFormPreset;
export type ErpRecord = EntityRecord;
export type ErpRefAutoSelect = EntityRefAutoSelect;
export type ErpStarterTemplate = EntityStarterTemplate;
export type ErpTone = ModuleTone;

const DEFAULT_COLUMN_COUNT = 6;

/** The status value of a record, lowercased, for matching `action.from`. */
export function recordStatus(surface: ErpEntitySurface, record: ErpRecord): string {
  return String(record[surface.statusField ?? 'status'] ?? '').toLowerCase();
}

export function tableFields(surface: ErpEntitySurface): readonly ErpEntityField[] {
  const explicit = surface.fields.some((f) => f.column !== undefined);
  if (explicit) return surface.fields.filter((f) => f.column);
  return surface.fields
    .filter((f) => f.type !== 'json' && f.type !== 'longtext')
    .slice(0, DEFAULT_COLUMN_COUNT);
}

export function formFields(surface: ErpEntitySurface, isNew = true): readonly ErpEntityField[] {
  return surface.fields.filter(
    (f) => !f.readOnly && f.form !== false && (isNew || f.form !== 'create'),
  );
}

/** Whether a quick create form can ask for `field`: it holds no linked records or rows. */
export function isQuickCreateField(field: ErpEntityField): boolean {
  return field.type !== 'ref' && field.type !== 'json' && !field.rows;
}

/**
 * Whether a quick create form can save a record of `surface`: every required
 * field it cannot ask for is already in `given`.
 */
export function canQuickCreate(
  surface: ErpEntitySurface,
  given: Readonly<Record<string, unknown>> = {},
): boolean {
  const known = { ...surface.baseFilter, ...given };
  return formFields(surface, true).every(
    (field) => !field.required || isQuickCreateField(field) || Boolean(known[field.key]),
  );
}

/** Whether `record` is a built-in row the surface must not edit or delete. */
export function isRecordLocked(surface: ErpEntitySurface, record: ErpRecord): boolean {
  const lock = surface.lockedWhen;
  if (!lock) return false;
  return Object.entries(lock).every(([key, value]) => record[key] === value);
}

/** Whether an existing record's `field` may change in its current status. */
export function isFieldEditable(
  surface: ErpEntitySurface,
  field: ErpEntityField,
  record: ErpRecord | null,
): boolean {
  if (!record || !field.editableIn) return true;
  return field.editableIn.includes(recordStatus(surface, record));
}

export function titleFieldOf(surface: ErpEntitySurface): string {
  if (surface.titleField) return surface.titleField;
  const text = surface.fields.find((f) => f.type === 'text' || f.type === 'email');
  return text?.key ?? surface.fields[0]?.key ?? 'id';
}

const numberFormat = new Intl.NumberFormat(undefined, { maximumFractionDigits: 2 });
const fractionFormat = new Intl.NumberFormat(undefined, { maximumSignificantDigits: 6 });

/** Two decimals, except a fraction below 1 (a gram in kilograms) keeps its digits. */
function formatNumber(n: number): string {
  return n !== 0 && Math.abs(n) < 1 ? fractionFormat.format(n) : numberFormat.format(n);
}

function currencyCode(value: unknown): string | undefined {
  const code = typeof value === 'string' ? value.trim().toUpperCase() : '';
  return code || undefined;
}

const LABEL_KEYS = [
  'full_name',
  'display_name',
  'name',
  'title',
  'label',
  'code',
  'number',
  'reference',
  'email',
];

/** A record noun inside a sentence: "New purchase order", keeping acronyms ("New B2B tier"). */
export function nounInSentence(noun: string): string {
  return noun
    .split(' ')
    .map((word) => (/^[A-Z][A-Z0-9]/.test(word) ? word : word.toLowerCase()))
    .join(' ');
}

/**
 * The columns `pickRecordLabel` reads on the records other records point at
 * most, so naming them does not fetch whole products or whole receipts. Only
 * columns the entity's default list returns belong here: one it leaves out
 * could win over the label shown today.
 */
const ENTITY_LABEL_FIELDS: Readonly<Record<string, readonly string[]>> = {
  Account: ['account_name'],
  Category: ['name', 'code'],
  Customer: ['full_name', 'email', 'customer_number'],
  Department: ['name', 'code'],
  Employee: ['full_name', 'email', 'employee_number'],
  Invoice: ['invoice_number', 'customer_name'],
  Product: ['name', 'sku', 'model_number', 'scale_number'],
  ProductVariant: ['name', 'sku', 'scale_number'],
  Register: ['name', 'code', 'register_number'],
  Sale: ['sale_number', 'invoice_number', 'customer_name', 'cashier_name'],
  SalesOrder: ['order_number', 'customer_name'],
  User: ['full_name', 'email'],
  Vendor: ['name', 'email', 'contact_name'],
  Warehouse: ['name', 'code', 'email'],
};

/** What to read of an `entity` record to label it; undefined reads the default columns. */
export function labelFields(entity: string): readonly string[] | undefined {
  return ENTITY_LABEL_FIELDS[entity];
}

/**
 * Extra metadata columns `RefPicker` dropdowns read so rows can surface
 * far-right context (such as a customer's owed/credit balance, phone, status,
 * product price, or invoice balance due) without fetching full records.
 */
const ENTITY_PICKER_FIELDS: Readonly<Record<string, readonly string[]>> = {
  Customer: [
    'full_name',
    'email',
    'phone',
    'customer_number',
    'account_balance',
    'store_credit_balance',
    'status',
  ],
  Product: ['name', 'sku', 'barcode', 'price', 'unit_of_measure'],
  ProductVariant: ['name', 'sku', 'barcode', 'price'],
  Invoice: ['invoice_number', 'customer_name', 'total', 'balance_due', 'status', 'currency'],
  SalesOrder: ['order_number', 'customer_name', 'total', 'status', 'currency'],
  Vendor: ['name', 'email', 'phone', 'contact_name'],
  Employee: ['full_name', 'email', 'employee_number', 'phone'],
};

/** Columns `RefPicker` asks for in dropdown option lists. */
export function pickerFields(entity: string): readonly string[] | undefined {
  return ENTITY_PICKER_FIELDS[entity] ?? ENTITY_LABEL_FIELDS[entity];
}

/** The human label of a referenced record (a customer's name, an invoice's number). */
export function pickRecordLabel(record: ErpRecord): string {
  for (const key of LABEL_KEYS) {
    const value = record[key];
    if (typeof value === 'string' && value.trim()) return value.trim();
  }
  const first = record['first_name'];
  const last = record['last_name'];
  const person = [first, last]
    .filter((v): v is string => typeof v === 'string' && v.trim() !== '')
    .join(' ');
  if (person) return person;
  // A document's own number before the name of the party it names (an invoice's customer).
  for (const suffixes of [['_number', 'sku'], ['_name']]) {
    for (const [key, value] of Object.entries(record)) {
      if (
        suffixes.some((suffix) => key === suffix || key.endsWith(suffix)) &&
        typeof value === 'string' &&
        value.trim()
      ) {
        return value.trim();
      }
    }
  }
  return typeof record.id === 'string' ? record.id.slice(0, 8) : '';
}

/**
 * A field value as display text; `''` for empty. `refLabels` maps referenced
 * ids to names; `fallbackCurrency` prices money fields without a currency key.
 */
export function formatFieldValue(
  field: ErpEntityField,
  record: ErpRecord,
  context: {
    readonly refLabels?: ReadonlyMap<string, string> | undefined;
    readonly fallbackCurrency?: string | undefined;
  } = {},
): string {
  const value = record[field.key];
  if (value === null || value === undefined || value === '') return '';
  switch (field.type) {
    case 'boolean':
      return value === true || value === 'true' ? 'Yes' : 'No';
    case 'enum': {
      const option = field.options?.find((o) => o.value === String(value));
      return option?.label ?? humanize(String(value));
    }
    case 'date':
      return formatDate(fieldDayOf(value) ?? value) || String(value);
    case 'datetime':
      return formatDateTime(value) || String(value);
    case 'number':
    case 'integer': {
      const n = Number(value);
      return Number.isFinite(n) ? formatNumber(n) : String(value);
    }
    case 'percent': {
      const n = Number(value);
      return Number.isFinite(n) ? `${formatNumber(n)}%` : String(value);
    }
    case 'money': {
      const n = Number(value);
      return Number.isFinite(n)
        ? formatMoney(
            n,
            currencyCode(record[field.currencyField ?? 'currency']) ?? context.fallbackCurrency,
          )
        : String(value);
    }
    case 'json':
      if (rowsSpec(field)) return rowsText(field, value, context);
      return typeof value === 'string' ? value : JSON.stringify(value);
    case 'ref':
      return context.refLabels?.get(String(value)) ?? String(value);
    default:
      return typeof value === 'object' ? JSON.stringify(value) : String(value);
  }
}

/** A rows field on one line: each row's shown values, "100 · 5%; 200 · 10%". */
function rowsText(
  field: ErpEntityField,
  value: unknown,
  context: Parameters<typeof formatFieldValue>[2],
): string {
  const spec = rowsSpec(field);
  if (!spec) return typeof value === 'string' ? value : JSON.stringify(value);
  return rowsFromValue(field, value)
    .map((row) =>
      visibleRowFields(spec, row)
        .filter((sub) => sub.column !== false)
        .map((sub) => formatFieldValue(sub, row, context))
        .filter(Boolean)
        .join(' · '),
    )
    .filter(Boolean)
    .join('; ');
}

export function fieldTone(field: ErpEntityField, record: ErpRecord): ErpTone | null {
  if (field.type === 'boolean') return record[field.key] === true ? 'good' : 'neutral';
  if (field.type !== 'enum') return null;
  return field.options?.find((o) => o.value === String(record[field.key]))?.tone ?? 'neutral';
}

/** `snake_case` / `kebab-case` → "Sentence case". */
export function humanize(token: string): string {
  const words = token.replace(/[_-]+/g, ' ').trim();
  return words ? words[0]!.toUpperCase() + words.slice(1) : token;
}

/** Record types whose screens call them something else. */
const ENTITY_NOUNS: Readonly<Record<string, string>> = {
  ApiKey: 'API key',
  ApprovalStandIn: 'stand-in for an approver',
  ApprovalWorkflow: 'approval request',
  BankSignOff: 'signed-off statement',
  CollectionNotice: 'payment reminder',
  CustomerCampaign: 'campaign',
  CustomerEnquiry: 'enquiry',
  Document: 'article',
  EInvoice: 'e-invoice',
  EmployeeChange: 'pay or job change',
  ImportHistory: 'import',
  KbBookmark: 'bookmark',
  POSKitchenTicket: 'kitchen ticket',
  POSKitchenTicketItem: 'kitchen ticket item',
  POSModifierGroup: 'modifier group',
  POSModifierOption: 'modifier option',
  POSTerminalConfig: 'POS terminal config',
  RFQ: 'RFQ',
  RmaItem: 'RMA item',
  RmaRequest: 'RMA request',
  SalesDelivery: 'delivery',
  SupportArticle: 'help article',
  TaxReport: 'tax return',
  Vendor: 'supplier',
  VendorContract: 'supplier contract',
  VendorItem: 'supplier price',
  VendorQuotation: 'supplier quotation',
};

/** A record type in plain words: "sales order" from "SalesOrder". */
export function entityNoun(entity: string): string {
  return (
    ENTITY_NOUNS[entity] ??
    entity
      .replace(/([a-z0-9])([A-Z])/g, '$1 $2')
      .replace(/([A-Z])([A-Z][a-z])/g, '$1 $2')
      .toLowerCase()
  );
}

/** Words at the start of a line: "Sales order", "E-invoice". */
export const startCase = (words: string): string => words.charAt(0).toUpperCase() + words.slice(1);

/** A form value that cannot become the field's type (malformed JSON). */
export class FieldValueError extends Error {
  readonly field: ErpEntityField;

  constructor(field: ErpEntityField, message: string) {
    super(message);
    this.name = 'FieldValueError';
    this.field = field;
  }
}

/** Form input strings → API payload values, typed per field. Throws {@link FieldValueError}. */
export function coerceFormValue(field: ErpEntityField, raw: string | boolean): unknown {
  if (field.type === 'boolean') return raw === true || raw === 'true';
  const text = typeof raw === 'string' ? raw.trim() : String(raw);
  if (rowsSpec(field)) {
    const checked = checkRows(field, parseRowsDraft(text));
    if (checked.message) throw new FieldValueError(field, checked.message);
    return checked.value;
  }
  if (text === '') return null;
  switch (field.type) {
    case 'number':
    case 'money':
    case 'percent': {
      const n = Number(text);
      return Number.isFinite(n) ? n : text;
    }
    case 'integer': {
      const n = Number(text);
      return Number.isInteger(n) ? n : text;
    }
    case 'json':
      try {
        return JSON.parse(text);
      } catch {
        throw new FieldValueError(field, `${field.label} is not valid JSON.`);
      }
    case 'datetime': {
      // `<input type="datetime-local">` is wall-clock time; send it with the browser's offset.
      const date = new Date(text);
      return Number.isNaN(date.getTime()) ? text : date.toISOString();
    }
    default:
      return text;
  }
}

/**
 * API value → the string an `<input>` shows. Defaults fill only a new record's
 * empty fields; an existing record's empty field stays empty.
 */
export function inputValueOf(
  field: ErpEntityField,
  value: unknown,
  isNew = false,
  defaultContext?: ErpFormDefaultContext,
): string {
  if (rowsSpec(field))
    return rowsDraftText(field, value ?? (isNew ? field.defaultValue : undefined));
  if (value === null || value === undefined) {
    if (!isNew) return '';
    if (field.defaultValue !== undefined) return String(field.defaultValue);
    if (field.defaultFrom !== undefined)
      return resolveDynamicDefault(field.defaultFrom, defaultContext);
    return '';
  }
  if (field.type === 'date' && typeof value === 'string')
    return fieldDayOf(value) ?? value.slice(0, 10);
  if (field.type === 'datetime' && typeof value === 'string') {
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) return value.slice(0, 16);
    const local = new Date(date.getTime() - date.getTimezoneOffset() * 60_000);
    return local.toISOString().slice(0, 16);
  }
  if (field.type === 'json')
    return typeof value === 'string' ? value : JSON.stringify(value, null, 2);
  return String(value);
}
