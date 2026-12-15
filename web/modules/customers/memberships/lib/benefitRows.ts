import type { EntityRecord } from '@linearbits/sdk';
import type { EntityRows } from '@erp/kit/rows';

const LABEL_KEYS = ['name', 'title', 'label', 'text', 'description'];

/** The words a stored benefit shows: the text itself, or an object's name. */
function benefitText(item: unknown): string {
  if (item === null || item === undefined) return '';
  if (typeof item !== 'object') return String(item);
  const record = item as Record<string, unknown>;
  for (const key of LABEL_KEYS) {
    const value = record[key];
    if (typeof value === 'string' && value.trim()) return value.trim();
  }
  return JSON.stringify(item);
}

/**
 * A membership tier's benefits: the `benefits` JSON list (the database only
 * asks for an array), written as plain text items ("Free delivery"). A stored
 * item that is an object keeps its shape unless its text is changed.
 */
export const BENEFIT_ROWS: EntityRows = {
  noun: 'benefit',
  scalar: true,
  empty: 'No benefits listed yet.',
  fields: [
    {
      key: 'benefit',
      label: 'Benefit',
      type: 'text',
      required: true,
      placeholder: 'Free delivery',
    },
  ],
  toRow: (item) =>
    typeof item === 'object' && item !== null
      ? { benefit: benefitText(item), stored: item }
      : { benefit: benefitText(item) },
  toItem: (row: EntityRecord) => {
    const text = String(row['benefit'] ?? '');
    const stored = row['stored'];
    return stored !== undefined && benefitText(stored) === text ? stored : text;
  },
};
