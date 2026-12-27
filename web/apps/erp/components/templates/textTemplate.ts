import type { TextTemplatePayload, TemplateTextPart } from '@linearbits/shared/templates/ui';

/** A text a template writes into, and the most characters it may hold. */
export interface TextTemplatePart extends TemplateTextPart {
  readonly maxLength?: number | undefined;
  /** What goes between typed text and added text; an empty line unless it says otherwise. */
  readonly separator?: string | undefined;
  /** Stands by itself, so a template with no words for it leaves what is typed, also when it replaces. */
  readonly separate?: boolean | undefined;
}

export type TextTemplateMode = 'add' | 'replace';

const GAP = /\[\[([^\][\n]{1,80})\]\]/g;

/**
 * The blanks a template left in finished text, such as `[[Delivery date]]`.
 * Forms that send or publish check this first, so a blank never reaches anyone.
 */
export function unfilledBlanks(...texts: readonly string[]): readonly string[] {
  const found = new Set<string>();
  for (const text of texts) {
    for (const match of text.matchAll(GAP)) found.add((match[1] ?? '').trim());
  }
  return [...found].filter(Boolean);
}

/** How many places are still to be written; the same blank twice counts twice. */
export const countBlanks = (text: string): number => [...text.matchAll(GAP)].length;

/** Where the next blank after `from` starts and ends, going back to the top at the end. */
export function nextBlank(text: string, from: number): readonly [number, number] | null {
  const spots = [...text.matchAll(GAP)].map((match) => [match.index, match[0].length] as const);
  const spot = spots.find(([at]) => at >= from) ?? spots[0];
  return spot ? [spot[0], spot[0] + spot[1]] : null;
}

/** "Fill in the delivery date first." for the blanks in `texts`; null when there are none. */
export function blankProblem(...texts: readonly string[]): string | null {
  const blanks = unfilledBlanks(...texts);
  if (blanks.length === 0) return null;
  return `Fill in the blanks first: ${blanks.join(', ')}.`;
}

export function hasText(payload: TextTemplatePayload | undefined): boolean {
  return Object.values(payload ?? {}).some((text) => text.trim() !== '');
}

/**
 * What the form holds after a template is used. Adding keeps every word that was
 * typed: a long text goes under it, and a one-line text only fills an empty field.
 */
export function mergeTemplateText(
  parts: readonly TextTemplatePart[],
  current: TextTemplatePayload,
  filled: TextTemplatePayload,
  mode: TextTemplateMode,
): TextTemplatePayload {
  const next: Record<string, string> = { ...current };
  for (const { key, multiline, separate, separator = '\n\n' } of parts) {
    const typed = current[key] ?? '';
    const text = (filled[key] ?? '').trim();
    if (separate && !text) continue;
    if (mode === 'replace' || !typed.trim()) next[key] = text;
    else if (multiline && text) next[key] = typed.trimEnd() + separator + text;
  }
  return next;
}

/** The first text that is over its limit, as a sentence; null when all fit. */
export function lengthProblem(
  parts: readonly TextTemplatePart[],
  payload: TextTemplatePayload,
): string | null {
  for (const { key, label, maxLength } of parts) {
    const length = (payload[key] ?? '').length;
    if (maxLength && length > maxLength) {
      return `${label} would be ${length - maxLength} characters too long. Shorten what is there first.`;
    }
  }
  return null;
}
