/**
 * Customer groups and segments (linear-erp `CustomerGroupsContent`,
 * `CustomerSegmentsContent`): a segment's `characteristics` and
 * `recommended_actions` are free JSON the segmentation job writes, read here
 * as rules ("Orders per year: 12 or more") and a to-do list.
 */

function parseJson(value: unknown): unknown {
  if (typeof value !== 'string') return value;
  const trimmed = value.trim();
  if (!trimmed.startsWith('{') && !trimmed.startsWith('[')) return trimmed || null;
  try {
    return JSON.parse(trimmed) as unknown;
  } catch {
    return trimmed;
  }
}

function sentence(token: string): string {
  const words = token.replace(/[_-]+/g, ' ').trim();
  return words ? words[0]!.toUpperCase() + words.slice(1) : token;
}

const OPERATORS: Readonly<Record<string, string>> = {
  min: 'at least',
  gte: 'at least',
  $gte: 'at least',
  gt: 'more than',
  $gt: 'more than',
  max: 'at most',
  lte: 'at most',
  $lte: 'at most',
  lt: 'under',
  $lt: 'under',
  eq: '',
  $eq: '',
  in: 'one of',
  $in: 'one of',
};

function describeValue(value: unknown): string {
  if (value === null || value === undefined || value === '') return '';
  if (Array.isArray(value))
    return value
      .map((v) => describeValue(v))
      .filter(Boolean)
      .join(', ');
  if (typeof value === 'boolean') return value ? 'Yes' : 'No';
  if (typeof value === 'object') {
    return Object.entries(value as Record<string, unknown>)
      .map(([key, inner]) => {
        const op = OPERATORS[key];
        const text = describeValue(inner);
        if (!text) return '';
        return op === undefined ? `${sentence(key)} ${text}` : `${op} ${text}`.trim();
      })
      .filter(Boolean)
      .join(' and ');
  }
  return String(value);
}

interface SegmentRule {
  readonly label: string;
  readonly value: string;
}

/** A segment's characteristics as readable rules; a plain list reads as unlabelled rules. */
export function segmentRules(raw: unknown): readonly SegmentRule[] {
  const value = parseJson(raw);
  if (value === null || value === undefined) return [];
  if (Array.isArray(value)) {
    return value
      .map((item) => {
        if (item && typeof item === 'object' && !Array.isArray(item)) {
          const row = item as Record<string, unknown>;
          const field = row['field'] ?? row['name'] ?? row['key'];
          if (typeof field === 'string') {
            const op =
              typeof row['operator'] === 'string'
                ? (OPERATORS[row['operator']] ?? row['operator'])
                : '';
            return { label: sentence(field), value: `${op} ${describeValue(row['value'])}`.trim() };
          }
        }
        return { label: '', value: describeValue(item) };
      })
      .filter((rule) => rule.value);
  }
  if (typeof value === 'object') {
    return Object.entries(value as Record<string, unknown>)
      .map(([key, inner]) => ({ label: sentence(key), value: describeValue(inner) }))
      .filter((rule) => rule.value);
  }
  return [{ label: '', value: String(value) }];
}

/** Recommended actions as plain lines. */
export function recommendedActions(raw: unknown): readonly string[] {
  const value = parseJson(raw);
  if (Array.isArray(value)) {
    return value
      .map((item) => {
        if (typeof item === 'string') return item.trim();
        if (item && typeof item === 'object') {
          const row = item as Record<string, unknown>;
          const text = row['action'] ?? row['title'] ?? row['name'] ?? row['description'];
          return typeof text === 'string' ? text.trim() : '';
        }
        return '';
      })
      .filter(Boolean);
  }
  if (value && typeof value === 'object') {
    return Object.entries(value as Record<string, unknown>)
      .map(([key, inner]) => (typeof inner === 'string' ? inner.trim() : sentence(key)))
      .filter(Boolean);
  }
  return typeof value === 'string' && value ? [value] : [];
}

/** Customers outside every group: all customers less the grouped ones (never below 0). */
export function ungrouped(total: number, counts: Iterable<number>): number {
  let grouped = 0;
  for (const count of counts) grouped += count;
  return Math.max(0, total - grouped);
}
