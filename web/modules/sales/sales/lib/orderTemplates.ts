import { localIsoDay } from '@erp/kit/days';
import type { ErpEntityField, ErpEntitySurface } from '@erp/kit/entity';
import { applyTemplateValues, type FormDraft } from '@erp/kit/formDraft';
import { countOf } from '@erp/kit/format';
import type { ItemUnit } from '@erp/kit/itemUnits';
import {
  movingDay,
  resolveRecordValues,
  templateKeepables,
  type KeepableValue,
  type RecordValues,
} from '@erp/kit/recordTemplates';
import { composerFields } from './composerFields';
import { text } from './documents';
import {
  hasProductLines,
  KIND_OPTIONS,
  newLine,
  type DocKind,
  type DocumentDraft,
  type LineDraft,
} from './orderComposer';

/**
 * A sales document as a template: its fields by column, `lines` in words and
 * products, and `prices` apart from them, so a price is only kept when asked
 * for. A product line never keeps its price: the server gives the current one.
 */

const CUSTOMER: ErpEntityField = {
  key: 'customerId',
  label: 'Customer',
  type: 'ref',
  refEntity: 'Customer',
};
const PAGE_FIELDS: readonly ErpEntityField[] = [
  CUSTOMER,
  { key: 'currency', label: 'Currency', type: 'text' },
  { key: 'discount', label: 'Discount amount', type: 'number' },
  { key: 'notes', label: 'Notes', type: 'longtext' },
];
const DOCUMENT_FIELDS: readonly ErpEntityField[] = KIND_OPTIONS.flatMap(composerFields).filter(
  (field, i, all) => all.findIndex((other) => other.key === field.key) === i,
);
const ALL_FIELDS = [...DOCUMENT_FIELDS, ...PAGE_FIELDS];

/** An order keeps its terms in a column of its own; a template has one text for all three. */
const ORDER_TERMS = 'terms_and_conditions';

/** Different on every document, so left out of a template until ticked. */
const ONE_OFF = new Set([
  'customerId',
  'currency',
  'discount',
  'deposit_amount',
  'sales_rep_id',
  'reference',
]);

export const ORDER_TEMPLATE_REFS = ALL_FIELDS.filter((field) => field.type === 'ref');

const TEMPLATE_SURFACE: ErpEntitySurface = {
  id: 'order-composer',
  title: 'Sales documents',
  noun: 'Sales document',
  entity: 'Quotation',
  resource: 'quotations',
  fields: ALL_FIELDS.filter((field) => field.key !== ORDER_TERMS),
};

interface TemplateLine {
  readonly productId?: string;
  readonly variantId?: string;
  readonly productName?: string;
  readonly description?: string;
  readonly quantity?: number;
  readonly unit?: ItemUnit;
  /** A percent off the line; an amount off is kept with the prices. */
  readonly discount?: number;
}
interface TemplatePrice {
  readonly price?: number;
  readonly discount?: number;
}

const rowsOf = <T>(value: unknown): readonly Partial<T>[] =>
  Array.isArray(value)
    ? value.map((item: unknown) => (item && typeof item === 'object' ? (item as Partial<T>) : {}))
    : [];
const positive = (value: unknown): number | null =>
  typeof value === 'number' && Number.isFinite(value) && value > 0 ? value : null;
const dropBlank = <T extends object>(item: T): T =>
  Object.fromEntries(Object.entries(item).filter(([, value]) => value !== undefined)) as T;

export function templateKinds(values: RecordValues): readonly DocKind[] {
  const kinds: unknown = values['kinds'];
  return Array.isArray(kinds) ? KIND_OPTIONS.filter((kind) => kinds.includes(kind)) : [];
}

function isBlankLine(line: LineDraft): boolean {
  return sameLine(newLine(), line) && !line.variantId;
}

/** Whether `line` still says what the template wrote; its quoted price and only variant may differ. */
function sameLine(laid: LineDraft, line: LineDraft): boolean {
  return (
    laid.productId === line.productId &&
    (!laid.variantId || laid.variantId === line.variantId) &&
    laid.description.trim() === line.description.trim() &&
    laid.quantity === line.quantity &&
    (laid.unit?.name ?? '') === (line.unit?.name ?? '') &&
    laid.discount === line.discount &&
    (laid.discount === 0 || laid.discountPercent === line.discountPercent) &&
    laid.manualPrice === line.manualPrice &&
    (!laid.manualPrice || laid.unitPrice === line.unitPrice)
  );
}

function toTemplateLine(line: LineDraft, laid: LaidOrderTemplate | null): TemplateLine {
  const said = line.description.trim();
  const words = laid?.words.get(line.id);
  // A month the template worked out is worked out again in the next document.
  const description = words?.said.trim() === said ? words.wording.trim() : said;
  return dropBlank<TemplateLine>({
    productId: line.productId || undefined,
    variantId: line.variantId || undefined,
    productName: line.productName || undefined,
    description: description && description !== line.productName ? description : undefined,
    quantity: line.quantity > 0 ? line.quantity : undefined,
    unit: line.unit ?? undefined,
    discount: line.discountPercent && line.discount > 0 ? line.discount : undefined,
  } as TemplateLine);
}

function toTemplatePrice(line: LineDraft): TemplatePrice {
  return dropBlank<TemplatePrice>({
    price: !line.productId && line.unitPrice > 0 ? line.unitPrice : undefined,
    discount: !line.discountPercent && line.discount > 0 ? line.discount : undefined,
  } as TemplatePrice);
}

/** What the template says for `key` before its days and months were worked out, while the form still shows it. */
function wordingOf(laid: LaidOrderTemplate | null, key: string, typed: string): string | undefined {
  const wording = laid?.wording[key];
  return typeof wording === 'string' && String(laid?.base[key] ?? '').trim() === typed
    ? wording.trim()
    : undefined;
}

/** The document as a template's values, or null while there is nothing to repeat. */
export function orderTemplateValues(
  kind: DocKind,
  draft: DocumentDraft,
  currency: string,
  today: string = localIsoDay(),
  laid: LaidOrderTemplate | null = null,
): RecordValues | null {
  const values: Record<string, unknown> = {};
  for (const field of composerFields(kind)) {
    const typed = (draft.fields[field.key] ?? '').trim();
    if (!typed) continue;
    const wording = wordingOf(laid, field.key, typed);
    const value =
      field.type === 'date'
        ? wording?.startsWith('@')
          ? wording
          : movingDay(typed, today)?.value
        : field.type === 'number' || field.type === 'money'
          ? Number(typed)
          : (wording ?? typed);
    if (value !== undefined) values[field.key === ORDER_TERMS ? 'terms' : field.key] = value;
  }
  const notes = draft.notes.trim();
  if (notes) values['notes'] = wordingOf(laid, 'notes', notes) ?? notes;
  if (Number(draft.discount) > 0) values['discount'] = Number(draft.discount);
  const lines = draft.lines.filter((line) => !isBlankLine(line));
  if (lines.length) values['lines'] = lines.map((line) => toTemplateLine(line, laid));
  const prices = lines.map(toTemplatePrice);
  if (prices.some((price) => Object.keys(price).length > 0)) values['prices'] = prices;
  if (Object.keys(values).length === 0) return null;
  if (draft.customerId) values['customerId'] = draft.customerId;
  if (draft.currency && draft.currency !== currency) values['currency'] = draft.currency;
  return values;
}

/** The documents a template made from these lines can start: words alone are only for an invoice. */
export function kindsFor(kind: DocKind, draft: DocumentDraft): readonly DocKind[] {
  const words = draft.lines.some((line) => !isBlankLine(line) && !line.productId);
  return hasProductLines(kind) || !words
    ? [kind, ...KIND_OPTIONS.filter((other) => other !== kind)]
    : [kind];
}

/** What a template can start in another company: no record or amount of the one it was saved in. */
export function orderTemplateElsewhere(values: RecordValues): RecordValues | null {
  const lines = rowsOf<TemplateLine>(values['lines']).filter((line) => !line.productId);
  const own = new Set(ORDER_TEMPLATE_REFS.map((field) => field.key));
  const left = Object.entries(values).filter(
    ([key]) => !own.has(key) && !['lines', 'prices', 'discount', 'deposit_amount'].includes(key),
  );
  if (lines.length) left.push(['lines', lines]);
  return left.some(([key]) => key !== 'kinds' && key !== 'currency')
    ? Object.fromEntries(left)
    : null;
}

const SHOWN_LINES = 2;

export function describeOrderTemplate(
  values: RecordValues,
  context: {
    readonly refLabels: ReadonlyMap<string, string>;
    readonly fallbackCurrency: string | undefined;
  },
): readonly KeepableValue[] {
  const lines = rowsOf<TemplateLine>(values['lines']);
  const prices = rowsOf<TemplatePrice>(values['prices']).filter(
    (price) => positive(price.price) || positive(price.discount),
  );
  const names = (resolveRecordValues({ lines }) as { lines: typeof lines }).lines.map(
    (line) => text(line.description) || text(line.productName) || 'Product',
  );
  const more = names.length - SHOWN_LINES;
  return [
    ...(lines.length
      ? [
          {
            key: 'lines',
            label: countOf(lines.length, 'line'),
            display: `${names.slice(0, SHOWN_LINES).join(', ')}${more > 0 ? ` and ${more} more` : ''}`,
            keep: true,
            value: values['lines'],
          },
        ]
      : []),
    ...(prices.length
      ? [
          {
            key: 'prices',
            label: 'Typed prices',
            display: `On ${countOf(prices.length, 'line')}. Products always take today’s price.`,
            keep: false,
            value: values['prices'],
          },
        ]
      : []),
    ...templateKeepables(TEMPLATE_SURFACE, termsAsOne(values), context).map((item) => ({
      ...item,
      keep:
        !ONE_OFF.has(item.key) && !(typeof item.value === 'string' && item.value.startsWith('@')),
    })),
  ];
}

function termsAsOne(values: RecordValues): RecordValues {
  const own = values[ORDER_TERMS];
  return own && !values['terms'] ? { ...values, terms: own } : values;
}

function linesOf(values: RecordValues): readonly LineDraft[] {
  const prices = rowsOf<TemplatePrice>(values['prices']);
  return rowsOf<TemplateLine>(values['lines']).map((item, i) => {
    const productId = text(item.productId);
    const price = productId ? null : positive(prices[i]?.price);
    const amountOff = positive(prices[i]?.discount);
    const percentOff = positive(item.discount);
    const units = positive(item.unit?.units);
    return {
      ...newLine(),
      productId,
      variantId: productId ? text(item.variantId) : '',
      description: text(item.description),
      quantity: positive(item.quantity) ?? 1,
      unit: productId && item.unit && units ? { ...item.unit, units } : null,
      unitPrice: price ?? 0,
      manualPrice: price !== null,
      discount: amountOff ?? percentOff ?? 0,
      discountPercent: amountOff === null,
    };
  });
}

/** A template as it was laid over the form, to tell what was typed since. */
export interface LaidOrderTemplate {
  readonly id: string | null;
  readonly base: FormDraft;
  readonly kept: readonly ErpEntityField[];
  readonly lines: ReadonlyMap<string, LineDraft>;
  /** The template's own values, whose days and months are not worked out yet. */
  readonly wording: RecordValues;
  /** The same for the words of a line, also of one that stayed from the template before. */
  readonly words: ReadonlyMap<string, { readonly said: string; readonly wording: string }>;
}

/** A deposit is a percent or an amount, never both. */
const DEPOSITS = [
  ['deposit_percent', 'deposit_amount'],
  ['deposit_amount', 'deposit_percent'],
] as const;

function toForm(draft: DocumentDraft): FormDraft {
  return {
    ...Object.fromEntries(
      DOCUMENT_FIELDS.map((field) => [field.key, draft.fields[field.key] ?? '']),
    ),
    customerId: draft.customerId,
    currency: draft.currency,
    discount: draft.discount,
    notes: draft.notes,
  };
}

function withForm(draft: DocumentDraft, form: FormDraft): DocumentDraft {
  const at = (key: string) => String(form[key] ?? '');
  return {
    ...draft,
    customerId: at('customerId'),
    currency: at('currency'),
    discount: at('discount'),
    notes: at('notes'),
    fields: {
      ...draft.fields,
      ...Object.fromEntries(DOCUMENT_FIELDS.map((field) => [field.key, at(field.key)])),
    },
  };
}

/** The template's kind of deposit when the other kind was typed and stays. */
function typedDeposit(
  form: FormDraft,
  base: FormDraft,
  values: RecordValues,
  fields: readonly ErpEntityField[],
): ErpEntityField | null {
  for (const [key, other] of DEPOSITS) {
    const field = fields.find((item) => item.key === key);
    const typed = fields.find((item) => item.key === other);
    if (!field || !typed || !values[key] || values[other]) continue;
    if (form[other] && form[other] !== base[other]) return { ...field, label: 'Deposit' };
  }
  return null;
}

/**
 * Lays a template over the form, or takes the last one off when `values` is
 * null. What was typed stays; lines nobody touched make way for the new ones.
 */
export function layOrderTemplate({
  id,
  values,
  kind,
  draft,
  start,
  laid,
  allowed,
  today,
}: {
  readonly id: string | null;
  readonly values: RecordValues | null;
  readonly kind: DocKind;
  readonly draft: DocumentDraft;
  readonly start: DocumentDraft;
  readonly laid: LaidOrderTemplate | null;
  /** Leaves out what the role cannot see on the form. */
  readonly allowed: (field: ErpEntityField) => boolean;
  readonly today?: string | undefined;
}): { readonly draft: DocumentDraft; readonly laid: LaidOrderTemplate } {
  const one = termsAsOne(values ?? {});
  const wording = one['terms'] ? { ...one, [ORDER_TERMS]: one['terms'] } : one;
  const resolved = resolveRecordValues(wording, today);
  const fields = ALL_FIELDS.filter(
    (field) => allowed(field) && (field.key !== 'currency' || kind !== 'SalesOrder'),
  );
  const initial = toForm(start);
  const form = toForm(draft);
  const base = laid?.base ?? initial;
  const applied = applyTemplateValues({ fields, initial, base, draft: form, values: resolved });
  const deposit = typedDeposit(form, base, resolved, fields);
  const added = linesOf(resolved);
  const wordings = rowsOf<TemplateLine>(wording['lines']);
  const own = draft.lines.filter((line) => {
    const before = laid?.lines.get(line.id);
    return !isBlankLine(line) && !(before && sameLine(before, line));
  });
  const lines = [...own, ...added];
  const visible = new Set(composerFields(kind).map((field) => field.key));
  return {
    draft: {
      ...withForm(draft, { ...form, ...applied.draft, ...(deposit ? { [deposit.key]: '' } : {}) }),
      lines: lines.length ? lines : [newLine()],
    },
    laid: {
      id,
      base: { ...initial, ...applied.base },
      kept: [
        ...applied.kept.filter((field) => field.key !== deposit?.key),
        ...(deposit ? [deposit] : []),
      ].filter((field) => visible.has(field.key) || PAGE_FIELDS.includes(field)),
      lines: new Map(added.map((line) => [line.id, line])),
      wording,
      words: new Map([
        ...own.flatMap((line) => {
          const words = laid?.words.get(line.id);
          return words ? [[line.id, words] as const] : [];
        }),
        ...added.map(
          (line, i) =>
            [line.id, { said: line.description, wording: text(wordings[i]?.description) }] as const,
        ),
      ]),
    },
  };
}

/** The template's values in place of what was typed over them. */
export function takeKeptValues(draft: DocumentDraft, laid: LaidOrderTemplate): DocumentDraft {
  const form = toForm(draft);
  for (const { key } of laid.kept) {
    form[key] = laid.base[key] ?? '';
    const deposit = DEPOSITS.find(([own]) => own === key);
    if (deposit && form[key]) form[deposit[1]] = '';
  }
  return withForm(draft, form);
}
