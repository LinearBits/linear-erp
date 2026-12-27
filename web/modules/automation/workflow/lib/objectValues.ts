import { hasTemplate } from './actions';
import { gatherGroups, spreadGroups, type FieldGroups } from './fieldGroups';
import { isValueSet, readStepValue, writeStepValue, type StepValue } from './stepValues';
import { isRecord } from './stepCodec';

/** One field of an object a step sends, and what it is set to. */
export interface ValueLine {
  readonly field: string;
  /** Nothing chosen yet, or something only text can show (`raw`). */
  readonly value: StepValue | undefined;
  /** A list or an object, kept as it was written. */
  readonly raw?: unknown;
}

function parsed(stored: unknown): unknown {
  if (typeof stored !== 'string') return stored;
  if (!stored.trim()) return {};
  try {
    return JSON.parse(stored) as unknown;
  } catch {
    return undefined;
  }
}

/** The fields of a stored object, in its order; null for text that is no object of its own. */
export function readValueLines(stored: unknown, groups?: FieldGroups): readonly ValueLine[] | null {
  if (stored === undefined || stored === null) return [];
  if (hasTemplate(stored) && !stored.trim().startsWith('{"')) return null;
  const object = parsed(stored);
  if (!isRecord(object)) return null;
  return Object.entries(spreadGroups(object, groups)).map(([field, raw]) => {
    if (raw === null) return { field, value: { from: 'nothing' } };
    if (raw === '' || raw === undefined) return { field, value: undefined };
    const value = readStepValue(raw);
    return value ? { field, value } : { field, value: undefined, raw };
  });
}

/** The object the lines stand for. A line without a value yet is an empty text. */
export function writeValueLines(lines: readonly ValueLine[]): Record<string, unknown> {
  return Object.fromEntries(
    lines.map(({ field, value, raw }) => [
      field,
      raw !== undefined ? raw : isValueSet(value) ? writeStepValue(value) : '',
    ]),
  );
}

/** The object as text somebody can edit, as the step stores it. */
export function objectText(stored: unknown, groups?: FieldGroups): string {
  if (stored === undefined || stored === null) return '';
  if (typeof stored === 'string') return stored;
  return JSON.stringify(isRecord(stored) ? gatherGroups(stored, groups) : stored, null, 2);
}
