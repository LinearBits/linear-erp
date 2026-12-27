import { createRuntimeToken } from '@/lib/runtime/appRuntimeTypes';
import { currentAppRuntime } from '@/lib/runtime/currentAppRuntime';

/** The company's rule behind a refused change. */
export interface RefusingRule {
  readonly key: string;
  readonly title: string;
}

const SAID = createRuntimeToken<Map<string, RefusingRule>>('erp/rule-refusals');
const KEPT = 20;
/** A shorter sentence ("Not allowed") may stand in another message by chance. */
const TELLING = 16;

const said = () => currentAppRuntime().get(SAID, () => new Map());
const plain = (text: string) => text.replace(/\s+/g, ' ').trim();

/** The rule that an error's `details` name (`{ rule, rule_title }`), or null. */
export function ruleBehind(details: unknown): RefusingRule | null {
  if (!details || typeof details !== 'object') return null;
  if (!('rule' in details) || !('rule_title' in details)) return null;
  const { rule: key, rule_title: title } = details;
  return typeof key === 'string' && key && typeof title === 'string'
    ? { key, title: title || key }
    : null;
}

/**
 * Called with every refused ERP answer: remembers which rule said what, so the
 * sentence leads to its rule wherever a screen shows it.
 */
export function noticeRuleRefusal(message: string, details: unknown): void {
  const words = plain(message);
  if (!words) return;
  const rules = said();
  // Said again, by this rule or by something else: the last one counts.
  rules.delete(words);
  const rule = ruleBehind(details);
  if (!rule) return;
  rules.set(words, rule);
  for (const oldest of rules.keys()) {
    if (rules.size <= KEPT) break;
    rules.delete(oldest);
  }
}

/** The rule whose refusal `text` shows, alone or inside a longer sentence. */
export function ruleRefusalIn(text: string): RefusingRule | null {
  const words = plain(text);
  const rules = said();
  const exact = rules.get(words);
  if (exact) return exact;
  for (const [refusal, rule] of [...rules].reverse()) {
    // Some screens end the sentence themselves, or run on from it.
    const sentence = refusal.replace(/\.$/, '');
    if (sentence.length >= TELLING && words.includes(sentence)) return rule;
  }
  return null;
}
