/**
 * What a person's own record template may hold. It is kept with their account,
 * apart from the record, its company and the permissions that guard both.
 */
import type { ErpEntityField, ErpEntitySurface } from './entity';
import { rowFromItem, rowsSpec, storedItems } from './rows';

/** What a template sets, by field. */
export type RecordValues = Readonly<Record<string, unknown>>;

/** `never` is not even offered; `offer` starts unticked; `keep` starts ticked. */
export type TemplateUse = 'never' | 'offer' | 'keep';

const CREDENTIAL =
  'password|passphrase|secret|token|api_?key|private_key|credentials?|pin|otp|cvc|cvv';
const CARD = 'card_(number|no)|(credit|debit|bank)_card';
const GOVERNMENT_ID =
  'national_(id|identity|insurance|number|no)|(civil|emirates)_id|passport|identity_(card|number|no)|iqama|ssn|social_(security|insurance)|id_(number|no)|' +
  '(tax|vat)_(id|number|no|registration)';
const PAY =
  'salary|salaries|wages?|overtime|compensation|hourly_rate|pay_(rate|basis)|(base|basic|gross|net|month|day|total|take_home)_pay';
const BANK = 'iban|swift|bic|routing_(number|no)|sort_code|(bank_)?account_(number|no)';
const CONSENT = 'consents?|consented|opt(ed)?_in|agree[ds]?_to';
/** A company names its own fields in its own language. */
const ARABIC =
  'رقم_قومي|الرقم_القومي|رقم_الهوية|بطاقة_الهوية|جواز_السفر|رقم_ضريبي|الرقم_الضريبي|راتب|الراتب|مرتب|المرتب|' +
  'أجر|الأجر|آيبان|ايبان|رقم_الحساب|الحساب_البنكي|تاريخ_الميلاد';

const words = (list: string) => new RegExp(`_(${list})_`, 'u');
const PRIVATE = words([CARD, GOVERNMENT_ID, PAY, BANK, CONSENT, ARABIC].join('|'));
/** Too short to look for in a label: "Pin to the top", "Name on the card". */
const PRIVATE_KEY = words(`${CREDENTIAL}|card`);
/** Words that are private as something typed, and harmless as an amount or a switch. */
const PRIVATE_TEXT = words('bank|birth|birthday|birthdate|dob');
/** The range a job is advertised with is not what a person is paid. */
const ADVERTISED_PAY = words('salary_(min|max|from|to|range)');

const PERSONAL = words(
  'nationality|citizenship|gender|sex|marital|religion|ethnicity|disability|medical|blood|relationship|next_of_kin|emergency',
);
const PERSONAL_TEXT = words(
  'address|street|city|postal|postcode|zip|contact|' +
    '(first|last|middle|family|full|given|contact|guest|candidate|invitee|patient)_name',
);
/** Only as the whole of a name's end: an "Email subject" is not somebody's email. */
const REACHED_AT = /_(phone|mobile|whatsapp|e_?mail)(_(number|no|address))?_(_|$)/u;
const TYPED = new Set(['text', 'longtext', 'email', 'phone', 'url', 'number', 'date']);

/** Records about one person's money, where every amount says what they are paid or owe. */
const PAY_RECORDS = new Set([
  'BenefitEnrollment',
  'CommissionEntry',
  'EmployeeLoan',
  'EmployeeSalaryComponent',
  'FinalSettlement',
  'PayrollPayItem',
  'PayrollPayment',
  'Payslip',
  'TipEntry',
]);

const snake = (text: string) => `_${text.toLowerCase().replace(/[^\p{L}\p{N}]+/gu, '_')}_`;

/**
 * Whether a template may hold `field`, worked out from what the field means, so
 * a new field or one the company added is covered by its name alone.
 */
export function templateUse(
  surface: Pick<ErpEntitySurface, 'entity'>,
  field: ErpEntityField,
): TemplateUse {
  // A reference names a record. Whose record it is, the caller knows.
  if (field.type === 'ref') return 'keep';
  const key = snake(field.key);
  const named = `${key}${snake(field.label)}`;
  if (ADVERTISED_PAY.test(key)) return 'offer';
  const amount = field.type === 'money' || field.type === 'percent';
  const typed = TYPED.has(field.type);
  if (
    PRIVATE_KEY.test(key) ||
    PRIVATE.test(named) ||
    (typed && PRIVATE_TEXT.test(named)) ||
    (amount && PAY_RECORDS.has(surface.entity))
  )
    return 'never';
  if (PERSONAL.test(named)) return 'offer';
  return typed && (PERSONAL_TEXT.test(named) || REACHED_AT.test(named)) ? 'offer' : 'keep';
}

/**
 * The company a template was saved in. Kept inside the values, so a copy or a
 * file of the template still says where it came from.
 */
export const TEMPLATE_COMPANY = '@company';

const companyOf = (values: RecordValues) => {
  const id = values[TEMPLATE_COMPANY];
  return typeof id === 'string' && id ? id : undefined;
};

/** A template with no company was saved before there was one to keep, and is used as it is. */
export function isFromElsewhere(values: RecordValues, companyId: string | undefined): boolean {
  const home = companyOf(values);
  return home !== undefined && home !== companyId;
}

/** Tells a person why part of a template is missing here. */
export const elsewhereNote = (what: string) => `Saved in another company, so ${what} are left out.`;

/** Whether the field holds another record's id. A unit is kept by its name, which every company has. */
const isReference = (field: ErpEntityField) => field.type === 'ref' && !field.refValueField;

function referencesIn(field: ErpEntityField, value: unknown): ReadonlySet<string> {
  const spec = rowsSpec(field);
  const columns = spec?.fields.filter(isReference) ?? [];
  if (!spec || columns.length === 0) return new Set();
  const ids = storedItems(value).flatMap((item) => {
    const row = rowFromItem(spec, item);
    return columns.map((column) => String(row[column.key] ?? ''));
  });
  return new Set(ids.filter(Boolean));
}

/** `value` without `ids`, wherever they sit: a list keeps its rows, each with that choice still open. */
function without(value: unknown, ids: ReadonlySet<string>): unknown {
  const gone = (item: unknown) => typeof item === 'string' && ids.has(item);
  if (Array.isArray(value))
    return value.filter((item) => !gone(item)).map((item) => without(item, ids));
  if (typeof value !== 'object' || value === null) return value;
  return Object.fromEntries(
    Object.entries(value)
      .filter(([, item]) => !gone(item))
      .map(([key, item]) => [key, without(item, ids)]),
  );
}

export interface SavedValues {
  readonly values: RecordValues;
  /** Fields that named records of the company it was saved in. */
  readonly leftOut: readonly ErpEntityField[];
}

/** The values the surface has a field for, without the private ones. */
function permitted(surface: ErpEntitySurface, values: RecordValues): Record<string, unknown> {
  return Object.fromEntries(
    surface.fields.flatMap((field) => {
      const value = values[field.key];
      const none = value === undefined || value === null || value === '';
      return none || templateUse(surface, field) === 'never' ? [] : [[field.key, value]];
    }),
  );
}

/**
 * Removes any private (`templateUse === 'never'`) values from a stored payload
 * while leaving `@company` and allowed fields untouched. Returns `null` when
 * nothing needed scrubbing.
 */
export function scrubPrivateValues(
  surface: ErpEntitySurface,
  stored: RecordValues,
): RecordValues | null {
  const fields = new Map(surface.fields.map((field) => [field.key, field]));
  let dirty = false;
  const cleaned: Record<string, unknown> = {};
  for (const [key, value] of Object.entries(stored)) {
    if (key === TEMPLATE_COMPANY) {
      cleaned[key] = value;
      continue;
    }
    const field =
      fields.get(key) ?? ({ key, label: key, type: 'text', column: false } as ErpEntityField);
    if (templateUse(surface, field) === 'never') {
      dirty = true;
      continue;
    }
    cleaned[key] = value;
  }
  return dirty ? cleaned : null;
}

/**
 * A saved template's values as the open company can use them: nothing private,
 * and no reference to another company's records.
 */
export function readSavedValues(
  surface: ErpEntitySurface,
  stored: RecordValues,
  companyId: string | undefined,
): SavedValues {
  const values = permitted(surface, stored);
  if (!isFromElsewhere(stored, companyId)) return { values, leftOut: [] };
  const leftOut = surface.fields.filter((field) => {
    if (!(field.key in values)) return false;
    if (isReference(field)) {
      delete values[field.key];
      return true;
    }
    const ids = referencesIn(field, values[field.key]);
    if (ids.size > 0) values[field.key] = without(storedItems(values[field.key]), ids);
    return ids.size > 0;
  });
  return { values, leftOut };
}

/**
 * What to keep for `values`. `before` is the template they change or copy: when
 * it came from another company, its references stay for the day that one is open.
 */
export function savedValues(
  surface: ErpEntitySurface,
  values: RecordValues,
  companyId: string | undefined,
  before?: RecordValues | undefined,
): RecordValues {
  const kept = permitted(surface, values);
  const held = before ? readSavedValues(surface, before, companyId).leftOut : [];
  for (const { key, type } of held) if (type === 'ref' || key in kept) kept[key] = before?.[key];
  const company = before && held.length > 0 ? companyOf(before) : companyId;
  return company ? { ...kept, [TEMPLATE_COMPANY]: company } : kept;
}
