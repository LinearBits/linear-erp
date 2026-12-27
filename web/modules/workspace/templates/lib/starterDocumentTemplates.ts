import type { EntityFormPreset, EntityStarterTemplate } from '@linearbits/sdk';
import type { DocumentKind } from './catalog';
import { INVOICE_STARTERS } from './starters/invoices';
import { PROJECT_INVOICE_STARTERS } from './starters/projectInvoices';
import { PURCHASE_ORDER_STARTERS } from './starters/purchaseOrders';
import { QUOTATION_STARTERS } from './starters/quotations';
import { SALES_ORDER_STARTERS } from './starters/salesOrders';
import type { StarterDocumentTemplate, StarterStyle } from './starters/types';

export { STARTER_STYLES } from './starters/types';
export type { StarterDocumentTemplate, StarterStyle } from './starters/types';

export const STARTER_DOCUMENT_TEMPLATES: readonly StarterDocumentTemplate[] = [
  ...INVOICE_STARTERS,
  ...PROJECT_INVOICE_STARTERS,
  ...QUOTATION_STARTERS,
  ...SALES_ORDER_STARTERS,
  ...PURCHASE_ORDER_STARTERS,
];

export function starterDocument(id: string): StarterDocumentTemplate | undefined {
  return STARTER_DOCUMENT_TEMPLATES.find((starter) => starter.id === id);
}

export function filterStarters({
  kind,
  style,
  query,
}: {
  readonly kind: DocumentKind | '';
  readonly style: StarterStyle | '';
  readonly query: string;
}): readonly StarterDocumentTemplate[] {
  const words = query.toLowerCase().split(/\s+/).filter(Boolean);
  return STARTER_DOCUMENT_TEMPLATES.filter((starter) => {
    if ((kind && starter.category !== kind) || (style && starter.style !== style)) return false;
    const text = `${starter.name} ${starter.when} ${starter.description}`.toLowerCase();
    return words.every((word) => text.includes(word));
  });
}

/** What installing a starter saves. A new default takes over what documents of its kind print with. */
export function starterRecord(starter: StarterDocumentTemplate, isDefault: boolean) {
  return {
    name: starter.name,
    category: starter.category,
    description: starter.description,
    content: starter.content,
    is_active: true,
    is_default: isDefault,
  };
}

export const DOCUMENT_TEMPLATE_PRESETS: readonly EntityFormPreset[] =
  STARTER_DOCUMENT_TEMPLATES.map((starter) => ({
    id: starter.id,
    label: starter.name,
    description: starter.when,
    values: starterRecord(starter, starter.defaultForKind === true),
  }));

export const DOCUMENT_STARTER_TEMPLATES: readonly EntityStarterTemplate[] =
  STARTER_DOCUMENT_TEMPLATES.map((starter) => ({
    id: starter.id,
    label: starter.name,
    description: starter.description,
    matchField: 'name',
    payload: starterRecord(starter, starter.defaultForKind === true),
  }));
