import type { DraftTemplateContext } from '@erp/components/templates/DraftTemplateBar';
import { localIsoDay } from '@erp/kit/days';
import type { ErpEntityField, ErpEntitySurface } from '@erp/kit/entity';
import { applyTemplateValues, type FormDraft } from '@erp/kit/formDraft';
import { countOf } from '@erp/kit/format';
import {
  movingDay,
  resolveRecordValues,
  templateKeepables,
  type KeepableValue,
  type RecordValues,
} from '@erp/kit/recordTemplates';
import { PAYMENT_TERMS } from './options';

/** A line of a purchase template. It has no price: an order takes the supplier's own. */
export interface PurchaseTemplateLine {
  readonly product: string;
  readonly variant: string;
  readonly quantity: string;
  readonly unit: string;
}

const PRODUCT: ErpEntityField = {
  key: 'product',
  label: 'Product',
  type: 'ref',
  refEntity: 'Product',
};
const SUPPLIER: ErpEntityField = {
  key: 'supplier',
  label: 'Supplier',
  type: 'ref',
  refEntity: 'Vendor',
};
const WAREHOUSE: ErpEntityField = {
  key: 'warehouse',
  label: 'Warehouse',
  type: 'ref',
  refEntity: 'Warehouse',
};

/** Asked suppliers, as ids; a form holds them joined. */
const SUPPLIERS = 'suppliers';

export const ORDER_FIELDS: readonly ErpEntityField[] = [
  SUPPLIER,
  { key: 'expected', label: 'Expected delivery', type: 'date' },
  { key: 'terms', label: 'Payment terms', type: 'enum', options: PAYMENT_TERMS },
  WAREHOUSE,
  { key: 'address', label: 'Delivery address', type: 'longtext' },
  { key: 'notes', label: 'Notes for the supplier', type: 'longtext' },
];
export const RFQ_FIELDS: readonly ErpEntityField[] = [
  { key: 'title', label: 'Title', type: 'text' },
  { key: 'due', label: 'Responses due', type: 'date' },
  { key: 'description', label: 'Description', type: 'longtext' },
  { key: SUPPLIERS, label: 'Suppliers to ask', type: 'text' },
];
export const REQUEST_FIELDS: readonly ErpEntityField[] = [
  WAREHOUSE,
  { key: 'needed', label: 'Needed by', type: 'date' },
  { key: 'notes', label: 'Notes for the buyer', type: 'longtext' },
];

/** Different each time, so left out of a template until ticked; days are too. */
const ONE_OFF = new Set(['supplier', SUPPLIERS, 'title']);

export const PURCHASE_TEMPLATE_REFS = [PRODUCT, SUPPLIER, WAREHOUSE];

/** The rows of a template that name records: its own values, each line and each supplier. */
export const purchaseTemplateRows = (values: RecordValues): readonly RecordValues[] => [
  values,
  ...templateLines(values).map(({ product }) => ({ product })),
  ...supplierIds(values[SUPPLIERS]).map((supplier) => ({ supplier })),
];

export const supplierIds = (value: unknown): readonly string[] =>
  (Array.isArray(value) ? value : typeof value === 'string' ? value.split(',') : []).filter(
    (id): id is string => typeof id === 'string' && id !== '',
  );

export function templateLines(values: RecordValues): readonly PurchaseTemplateLine[] {
  const rows = Array.isArray(values['lines']) ? (values['lines'] as readonly unknown[]) : [];
  const str = (value: unknown) => (typeof value === 'string' ? value : '');
  return rows.flatMap((row) => {
    const item = (row && typeof row === 'object' ? row : {}) as Record<string, unknown>;
    if (!str(item['product'])) return [];
    return {
      product: str(item['product']),
      variant: str(item['variant']),
      quantity: Number(item['quantity']) > 0 ? String(item['quantity']) : '1',
      unit: str(item['unit']),
    };
  });
}

/** The page as a template's values, or null while there is nothing to repeat. */
export function purchaseTemplateValues(
  fields: readonly ErpEntityField[],
  form: FormDraft,
  lines: readonly PurchaseTemplateLine[],
  today: string = localIsoDay(),
  laid: LaidPurchaseTemplate | null = null,
): RecordValues | null {
  const values: Record<string, unknown> = {};
  const kept = lines
    .filter((line) => line.product)
    .map(({ product, variant, quantity, unit }) => ({
      product,
      ...(variant ? { variant } : {}),
      quantity,
      ...(unit ? { unit } : {}),
    }));
  if (kept.length) values['lines'] = kept;
  for (const field of fields) {
    const typed = String(form[field.key] ?? '').trim();
    if (!typed) continue;
    // A day or month the template worked out is worked out again the next time.
    const raw = laid?.wording[field.key];
    const wording =
      typeof raw === 'string' && String(laid?.base[field.key] ?? '').trim() === typed
        ? raw.trim()
        : undefined;
    const value =
      field.type === 'date'
        ? wording?.startsWith('@')
          ? wording
          : movingDay(typed, today)?.value
        : field.key === SUPPLIERS
          ? supplierIds(typed)
          : (wording ?? typed);
    if (value !== undefined) values[field.key] = value;
  }
  const repeats = Object.keys(values).some((key) => key !== 'supplier' && key !== SUPPLIERS);
  return repeats ? values : null;
}

/** Records of one company, and the address its goods go to. */
const OF_COMPANY = new Set(['lines', 'supplier', SUPPLIERS, 'warehouse', 'address']);

/** What a template can start in another company, or null when that is nothing. */
export function purchaseTemplateElsewhere(values: RecordValues): RecordValues | null {
  const left = Object.entries(values).filter(([key]) => !OF_COMPANY.has(key));
  return left.length ? Object.fromEntries(left) : null;
}

const SHOWN = 2;
const named = (ids: readonly string[], labels: ReadonlyMap<string, string>, one: string) => {
  const names = ids.slice(0, SHOWN).map((id) => labels.get(id) ?? one);
  const more = ids.length - names.length;
  return `${names.join(', ')}${more > 0 ? ` and ${more} more` : ''}`;
};

export const describePurchaseTemplate =
  (fields: readonly ErpEntityField[]) =>
  (values: RecordValues, context: DraftTemplateContext): readonly KeepableValue[] => {
    const surface: ErpEntitySurface = {
      id: 'purchase-template',
      title: 'Purchasing',
      noun: 'Purchase',
      entity: 'PurchaseOrder',
      resource: 'purchaseorder',
      fields: fields.filter((field) => field.key !== SUPPLIERS),
    };
    const lines = templateLines(values);
    const suppliers = supplierIds(values[SUPPLIERS]);
    const list = (key: string, label: string, display: string, keep: boolean) => ({
      key,
      label,
      display,
      keep,
      value: values[key],
    });
    return [
      ...(lines.length
        ? [
            list(
              'lines',
              countOf(lines.length, 'line'),
              named(
                lines.map((line) => line.product),
                context.refLabels,
                'Product',
              ),
              true,
            ),
          ]
        : []),
      ...templateKeepables(surface, values, context).map((item) => ({
        ...item,
        keep:
          !ONE_OFF.has(item.key) && !(typeof item.value === 'string' && item.value.startsWith('@')),
      })),
      ...(suppliers.length
        ? [
            list(
              SUPPLIERS,
              countOf(suppliers.length, 'supplier'),
              named(suppliers, context.refLabels, 'Supplier'),
              false,
            ),
          ]
        : []),
    ];
  };

export interface LaidPurchaseTemplate {
  readonly id: string | null;
  readonly base: FormDraft;
  readonly kept: readonly ErpEntityField[];
  /** The template's own values, whose days and months are not worked out yet. */
  readonly wording: RecordValues;
}

/** A template's fields over the page's; what was typed since the last one stays. */
export function layPurchaseTemplate({
  id,
  values,
  fields,
  form,
  laid,
  today,
}: {
  readonly id: string | null;
  readonly values: RecordValues | null;
  readonly fields: readonly ErpEntityField[];
  readonly form: FormDraft;
  readonly laid: LaidPurchaseTemplate | null;
  readonly today?: string | undefined;
}): {
  readonly form: FormDraft;
  readonly laid: LaidPurchaseTemplate;
  readonly lines: readonly PurchaseTemplateLine[];
} {
  const resolved = values ? resolveRecordValues(values, today) : {};
  const initial = Object.fromEntries(fields.map((field) => [field.key, '']));
  const applied = applyTemplateValues({
    fields,
    initial,
    base: laid?.base ?? initial,
    draft: form,
    values: resolved,
  });
  return {
    form: applied.draft,
    laid: { id, base: applied.base, kept: applied.kept, wording: values ?? {} },
    lines: templateLines(resolved),
  };
}
