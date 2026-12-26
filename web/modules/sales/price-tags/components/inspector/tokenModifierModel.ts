import { tokenRanges, type TokenRange } from '../../lib/bindings';
import type { ModifierHelp } from '../../lib/tokenModifiers';
import type { ProjectVariable } from '../../lib/types';

export interface ModifierEdit {
  content: string;
  selectionStart: number;
  selectionEnd: number;
}

/**
 * The field a modifier button applies to: the one holding the cursor, else the
 * nearest one before it, else the first one after it.
 */
export function targetToken(
  content: string,
  cursor: number,
  variables?: readonly ProjectVariable[],
): TokenRange | null {
  const ranges = tokenRanges(content, variables);
  const holding = ranges.find((range) => range.start < cursor && cursor <= range.end);
  if (holding) return holding;
  const before = ranges.filter((range) => range.end <= cursor).pop();
  return before ?? ranges[0] ?? null;
}

/** Appends |modifier to the target field, selecting any argument to type over. */
export function addModifier(
  content: string,
  cursor: number,
  help: ModifierHelp,
  variables?: readonly ProjectVariable[],
): ModifierEdit | null {
  const text = String(content ?? '');
  const range = targetToken(text, Math.min(Math.max(0, cursor), text.length), variables);
  if (!range) return null;
  const insertAt = range.end - 1;
  const inserted = `|${help.snippet}`;
  const next = text.slice(0, insertAt) + inserted + text.slice(insertAt);
  const offset = help.placeholder ? help.snippet.lastIndexOf(help.placeholder) : -1;
  if (offset < 0) {
    const after = range.end + inserted.length;
    return {
      content: next,
      selectionStart: after,
      selectionEnd: after,
    };
  }
  const start = insertAt + 1 + offset;
  return {
    content: next,
    selectionStart: start,
    selectionEnd: start + (help.placeholder?.length ?? 0),
  };
}
