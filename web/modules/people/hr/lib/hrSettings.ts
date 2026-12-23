function differs(before: unknown, value: unknown): boolean {
  if (Array.isArray(value) && value.some((item) => typeof item === 'object'))
    return JSON.stringify(value) !== JSON.stringify(before);
  if (Array.isArray(value) && Array.isArray(before)) {
    const kept = new Set<unknown>(before);
    return value.length !== kept.size || value.some((item) => !kept.has(item));
  }
  return !Object.is(value, before);
}

/**
 * The drafted fields that differ from what was read: each against its stored
 * value, plain lists compared as sets (weekend days toggled off and on again are not
 * a change), lists of rows in their order. A save sends only these, so a setting the form never touched
 * keeps its stored value.
 */
export function changedSettings<T extends object>(stored: T, draft: Partial<T> | null): Partial<T> {
  if (draft === null) return {};
  const read = new Map<string, unknown>(Object.entries(stored));
  return Object.fromEntries(
    Object.entries(draft).filter(([key, value]) => differs(read.get(key), value)),
  ) as Partial<T>;
}

/** Whether a settings draft differs from what was read (`changedSettings`). */
export function settingsChanged<T extends object>(stored: T, draft: Partial<T> | null): boolean {
  return Object.keys(changedSettings(stored, draft)).length > 0;
}

/** Weekly and every-two-weeks pay count their periods from a date one period starts on. */
export function needsPayAnchor(frequency: string | undefined): boolean {
  return frequency === 'weekly' || frequency === 'biweekly';
}
