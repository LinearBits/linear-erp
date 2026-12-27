import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import type { ErpEntityField, ErpRecord } from '@erp/kit/entity';
import { countOf, formatDate } from '@erp/kit/format';

/** One thing a segment asks of its members, as `setSegmentRules` takes it. */
export interface SegmentRule {
  readonly field: string;
  readonly op: string;
  readonly value?: unknown;
  readonly days?: number;
}

export type SegmentMatch = 'all' | 'any';

export interface SegmentFigures {
  readonly customers: number;
  readonly avg_spent: number;
  readonly avg_orders: number;
}

/** A rule as the form holds it. */
export interface RuleDraft {
  readonly key: string;
  readonly field: string;
  readonly op: string;
  readonly value: string;
  readonly values: readonly string[];
  readonly days: string;
}

interface Choice {
  readonly value: string;
  readonly label: string;
}

const AMOUNT_OPS: readonly Choice[] = [
  { value: 'at_least', label: 'at least' },
  { value: 'at_most', label: 'at most' },
];
const LIST_OPS: readonly Choice[] = [
  { value: 'in', label: 'is one of' },
  { value: 'not_in', label: 'is none of' },
];
const FILLED_OPS: readonly Choice[] = [
  { value: 'filled', label: 'is filled in' },
  { value: 'empty', label: 'is empty' },
];

const STANDARD: readonly (Choice & { readonly ops: readonly Choice[] })[] = [
  { value: 'spent', label: 'Spent', ops: AMOUNT_OPS },
  { value: 'orders', label: 'Number of purchases', ops: AMOUNT_OPS },
  {
    value: 'last_purchase',
    label: 'Last purchase',
    ops: [
      { value: 'within', label: 'in the last' },
      { value: 'before', label: 'longer ago than' },
      { value: 'never', label: 'never bought' },
    ],
  },
  { value: 'group', label: 'Customer group', ops: LIST_OPS },
  { value: 'city', label: 'City', ops: LIST_OPS },
  { value: 'tag', label: 'Tag', ops: LIST_OPS },
  {
    value: 'birthday',
    label: 'Birthday',
    ops: [
      { value: 'this_month', label: 'this month' },
      { value: 'within', label: 'in the next' },
      { value: 'in_month', label: 'in month' },
      ...FILLED_OPS,
    ],
  },
];

const isAmount = (field: string) => field === 'spent' || field === 'orders';
export const isList = (field: string) => field === 'group' || field === 'city' || field === 'tag';

/** What a rule can be about: the standard details, then the company's own fields. */
export function ruleFields(own: readonly ErpEntityField[]): readonly Choice[] {
  return [...STANDARD, ...own.map((f) => ({ value: f.key, label: f.label }))];
}

/** What can be asked of `field`. */
export function ruleOps(field: string, own: readonly ErpEntityField[]): readonly Choice[] {
  const standard = STANDARD.find((f) => f.value === field);
  if (standard) return standard.ops;
  const type = own.find((f) => f.key === field)?.type;
  const is = [
    { value: 'is', label: 'is' },
    { value: 'is_not', label: 'is not' },
  ];
  if (type === 'number') return [...is, ...AMOUNT_OPS, ...FILLED_OPS];
  if (type === 'date') {
    return [
      ...is,
      { value: 'at_least', label: 'on or after' },
      { value: 'at_most', label: 'on or before' },
      ...FILLED_OPS,
    ];
  }
  if (type === 'text') return [...is, { value: 'contains', label: 'contains' }, ...FILLED_OPS];
  return [...is, ...FILLED_OPS];
}

export function newRule(field = 'spent', own: readonly ErpEntityField[] = []): RuleDraft {
  return {
    key: crypto.randomUUID(),
    field,
    op: ruleOps(field, own)[0]?.value ?? 'is',
    value: '',
    values: [],
    days: field === 'last_purchase' ? '90' : field === 'birthday' ? '30' : '',
  };
}

export function storedRules(record: ErpRecord | undefined): readonly SegmentRule[] {
  const raw = record?.['rules'];
  return Array.isArray(raw) ? (raw as SegmentRule[]) : [];
}

export function draftsOf(rules: readonly SegmentRule[]): readonly RuleDraft[] {
  return rules.map((rule) => ({
    ...newRule(rule.field),
    op: rule.op,
    value: rule.value == null || Array.isArray(rule.value) ? '' : String(rule.value),
    values: Array.isArray(rule.value) ? rule.value.map(String) : [],
    days: rule.days ? String(rule.days) : '',
  }));
}

export type RulesAnswer =
  | { readonly ok: true; readonly rules: readonly SegmentRule[] }
  | { readonly ok: false; readonly key: string; readonly error: string };

const wrong = (rule: RuleDraft, error: string): RulesAnswer => ({
  ok: false,
  key: rule.key,
  error,
});

/** The rules a form asks for, or what is still missing on one of them. */
export function rulesFrom(drafts: readonly RuleDraft[]): RulesAnswer {
  const rules: SegmentRule[] = [];
  for (const draft of drafts) {
    const { field, op } = draft;
    const days = Number(draft.days);
    const typed = draft.value.trim();
    const badDays = !Number.isInteger(days) || days < 0 || days > 3650;
    if (isAmount(field)) {
      const value = Number(typed);
      if (!typed || !Number.isFinite(value) || value < 0) {
        return wrong(draft, 'Enter a number of 0 or more.');
      }
      if (field === 'orders' && !Number.isInteger(value)) {
        return wrong(draft, 'Enter a whole number.');
      }
      if (badDays) return wrong(draft, 'Enter up to 3650 days, or leave the days empty.');
      rules.push({ field, op, value, ...(days ? { days } : {}) });
    } else if (field === 'last_purchase') {
      if (op !== 'never' && (badDays || days < 1)) {
        return wrong(draft, 'Enter between 1 and 3650 days.');
      }
      rules.push(op === 'never' ? { field, op } : { field, op, days });
    } else if (field === 'birthday') {
      if (op === 'within') {
        if (!Number.isInteger(days) || days < 1 || days > 365) {
          return wrong(draft, 'Enter between 1 and 365 days.');
        }
        rules.push({ field, op, days });
      } else if (op === 'in_month') {
        if (draft.values.length === 0) return wrong(draft, 'Choose at least one month.');
        rules.push({ field, op, value: draft.values });
      } else {
        rules.push({ field, op });
      }
    } else if (isList(field)) {
      if (draft.values.length === 0) return wrong(draft, 'Choose at least one.');
      rules.push({ field, op, value: draft.values });
    } else if (op === 'filled' || op === 'empty') {
      rules.push({ field, op });
    } else {
      if (!typed) return wrong(draft, 'Enter a value.');
      rules.push({ field, op, value: typed });
    }
  }
  return { ok: true, rules };
}

/** Whether a form still says what is stored. */
export function sameRules(drafts: readonly RuleDraft[], stored: readonly SegmentRule[]): boolean {
  const plain = (list: readonly RuleDraft[]) =>
    JSON.stringify(
      list.map(({ field, op, value, values, days }) => [field, op, value, values, days]),
    );
  return plain(drafts) === plain(draftsOf(stored));
}

export interface RuleWords {
  readonly money: (value: number) => string;
  readonly own: readonly ErpEntityField[];
  /** A customer group's name; without one the groups are counted. */
  readonly groupName?: ((id: string) => string | undefined) | undefined;
}

/** A rule in words: "Spent at least $500.00 in the last 90 days". */
export function describeRule(rule: SegmentRule, words: RuleWords): string {
  const { field, op } = rule;
  const list = Array.isArray(rule.value) ? rule.value.map(String) : [];
  const span = rule.days ? ` in the last ${countOf(rule.days, 'day')}` : '';
  const least = op === 'at_most' ? 'at most' : 'at least';
  switch (field) {
    case 'spent':
      return `Spent ${least} ${words.money(Number(rule.value))}${span}`;
    case 'orders':
      return `Bought ${least} ${countOf(Number(rule.value), 'time')}${span}`;
    case 'last_purchase':
      if (op === 'never') return 'Never bought anything';
      return op === 'within'
        ? `Bought in the last ${countOf(rule.days ?? 0, 'day')}`
        : `Last bought more than ${countOf(rule.days ?? 0, 'day')} ago`;
    case 'group': {
      const names = list.map((id) => words.groupName?.(id)).filter(Boolean);
      const said =
        names.length === list.length ? names.join(' or ') : countOf(list.length, 'chosen group');
      return `${op === 'not_in' ? 'Not in' : 'In'} ${said}`;
    }
    case 'city':
      return `${op === 'not_in' ? 'Not in' : 'Lives in'} ${list.join(' or ')}`;
    case 'tag':
      return `${op === 'not_in' ? 'Not tagged' : 'Tagged'} ${list.join(' or ')}`;
    case 'birthday': {
      if (op === 'this_month') return 'Birthday this month';
      if (op === 'within') return `Birthday in the next ${countOf(rule.days ?? 0, 'day')}`;
      if (op === 'in_month') return `Birthday in ${list.join(', ')}`;
      return op === 'filled' ? 'Birthday is recorded' : 'Birthday is empty';
    }
  }
  const mine = words.own.find((f) => f.key === field);
  const label = mine?.label ?? 'A field no longer in use';
  const asked = ruleOps(field, words.own).find((o) => o.value === op)?.label ?? op;
  if (op === 'filled' || op === 'empty') return `${label} ${asked}`;
  const raw = String(rule.value);
  const shown =
    mine?.options?.find((o) => o.value === raw)?.label ??
    (mine?.type === 'date' ? formatDate(raw) : raw);
  return `${label} ${asked} ${shown}`;
}

export interface SegmentMember {
  readonly customer: ErpRecord;
  readonly orders: number;
  readonly spent: number;
  readonly last_purchase_on?: string;
}

function refreshed(segmentId: string): void {
  invalidateErpResources('entity:CustomerSegment');
  invalidateErpResources(`customers:segment-members:${segmentId}`);
}

export async function saveSegmentRules(
  segmentId: string,
  match: SegmentMatch,
  rules: readonly SegmentRule[],
): Promise<SegmentFigures> {
  const figures = await callErpFunction<SegmentFigures>('setSegmentRules', {
    segment_id: segmentId,
    match,
    rules,
  });
  refreshed(segmentId);
  return figures;
}

export async function refreshSegment(segmentId: string): Promise<SegmentFigures> {
  try {
    return await callErpFunction<SegmentFigures>('refreshSegment', { segment_id: segmentId });
  } finally {
    refreshed(segmentId);
  }
}

export function previewRules(
  match: SegmentMatch,
  rules: readonly SegmentRule[],
  signal: AbortSignal,
): Promise<SegmentFigures> {
  return callErpFunction<SegmentFigures>('previewSegmentRules', { match, rules }, signal);
}

export function fetchSegmentMembers(
  segmentId: string,
  offset: number,
  limit: number,
  signal: AbortSignal,
): Promise<{ readonly members: readonly SegmentMember[]; readonly total: number }> {
  return callErpFunction('listSegmentMembers', { segment_id: segmentId, limit, offset }, signal);
}

export function fetchSegmentChoices(
  signal: AbortSignal,
): Promise<{ readonly cities: readonly string[]; readonly tags: readonly string[] }> {
  return callErpFunction('listSegmentChoices', {}, signal);
}
