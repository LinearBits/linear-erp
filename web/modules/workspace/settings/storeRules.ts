/**
 * Company rules kept as `system_settings` rows per category and read by the
 * till and stock code (`backend/erp/internal/pkg/inventorysettings`,
 * `possettings`). `getModuleSettings` reads a category and says whether the
 * caller may save it; `saveModuleSettings` writes only the keys sent.
 * Defaults are the backend's: what a company that never saved anything gets.
 * The groups themselves live in `storeRuleGroups.ts`.
 */

import { RULE_GROUPS } from './storeRuleGroups';
import { printerInput, printerRule } from './lib/kitchenPrinterRule';
import type { RuleGroup, RuleValue, StoreRule } from './storeRuleTypes';

export { RULE_GROUPS };
export type { RuleGroup, RuleValue, StoreRule };

/** A stored `setting_value` (JSON, or JSON text) as the rule's type; null when unreadable. */
function readRuleValue(rule: StoreRule, raw: unknown): RuleValue | null {
  let value = raw;
  if (
    typeof value === 'string' &&
    ((rule.type !== 'digits' && rule.type !== 'printer') || value.startsWith('"'))
  ) {
    try {
      value = JSON.parse(value) as unknown;
    } catch {
      return null;
    }
  }
  switch (rule.type) {
    case 'boolean':
      return typeof value === 'boolean' ? value : null;
    case 'number':
    case 'integer':
      return typeof value === 'number' && Number.isFinite(value) ? value : null;
    case 'digits':
      return typeof value === 'string' || typeof value === 'number' ? String(value) : null;
    case 'printer':
      return typeof value === 'string' ? value : null;
  }
}

/** The rule group for `category`; every category has one. */
export function ruleGroup(category: RuleGroup['category']): RuleGroup {
  const group = RULE_GROUPS.find((g) => g.category === category);
  if (!group) throw new Error(`No rule group for ${category}`);
  return group;
}

/** Saved values by key for the rules of a group; a key never saved holds its default. */
export function currentRuleValues(
  group: RuleGroup,
  rows: readonly Readonly<Record<string, unknown>>[],
): Record<string, RuleValue> {
  const stored = new Map<string, unknown>();
  for (const row of rows) {
    const key = row['setting_key'];
    if (typeof key === 'string') stored.set(key, row['setting_value']);
  }
  const values: Record<string, RuleValue> = {};
  for (const rule of group.sections.flatMap((s) => s.rules)) {
    values[rule.key] =
      (stored.has(rule.key) ? readRuleValue(rule, stored.get(rule.key)) : null) ??
      rule.defaultValue;
  }
  return values;
}

/** Form text → a value to save, or an error sentence. */
export function parseRuleInput(
  rule: StoreRule,
  input: string,
): { readonly value: RuleValue } | { readonly error: string } {
  const text = input.trim();
  if (rule.type === 'digits') {
    if (text === '' && rule.defaultValue === '') return { value: '' };
    const max = rule.maxLength ?? 8;
    return new RegExp(`^\\d{1,${max}}$`).test(text)
      ? { value: text }
      : { error: `${rule.label}: use 1 to ${max} digits.` };
  }
  if (rule.type === 'printer') return printerRule(rule.label, text);
  if (text === '' && rule.unsetValue !== undefined) return { value: rule.unsetValue };
  const n = Number(text);
  if (text === '' || !Number.isFinite(n)) return { error: `${rule.label}: enter a number.` };
  if (rule.type === 'integer' && !Number.isInteger(n))
    return { error: `${rule.label}: enter a whole number.` };
  if (rule.min !== undefined && n < rule.min)
    return { error: `${rule.label}: at least ${rule.min}.` };
  if (rule.max !== undefined && n > rule.max)
    return { error: `${rule.label}: at most ${rule.max}.` };
  return { value: n };
}

/** A value as the form's input text. */
export function ruleInputText(rule: StoreRule, value: RuleValue): string {
  if (typeof value === 'boolean') return '';
  if (rule.type === 'printer') return printerInput(String(value));
  if (rule.unsetValue !== undefined && value === rule.unsetValue) return '';
  return String(value);
}

/** `saveModuleSettings` values for the keys that changed. */
export function changedRuleValues(
  group: RuleGroup,
  saved: Readonly<Record<string, RuleValue>>,
  next: Readonly<Record<string, RuleValue>>,
): { key: string; value: string; data_type: string }[] {
  const out: { key: string; value: string; data_type: string }[] = [];
  for (const rule of group.sections.flatMap((s) => s.rules)) {
    const value = next[rule.key];
    if (value === undefined || value === saved[rule.key]) continue;
    out.push({
      key: rule.key,
      value: JSON.stringify(value),
      data_type:
        typeof value === 'boolean' ? 'boolean' : typeof value === 'number' ? 'number' : 'string',
    });
  }
  return out;
}
