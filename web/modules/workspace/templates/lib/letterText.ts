import type { LetterPayload } from './letters/letterParts';

export type LetterBlock =
  | { readonly kind: 'text'; readonly text: string }
  | { readonly kind: 'list'; readonly items: readonly string[] }
  | { readonly kind: 'facts'; readonly rows: readonly (readonly [label: string, value: string])[] };

/** "First day: May 3". The label is short and has no full stop, so a sentence is not a fact. */
const FACT = /^([^:.!?؟]{2,40}): (\S.*)$/;
const ITEM = /^[-•] (.+)$/;

/**
 * A letter's plain text as blocks: a run of "- " lines is a list, and two or
 * more "Label: value" lines in a row are a small table.
 */
export function letterBlocks(body: string): readonly LetterBlock[] {
  return body
    .split(/\n{2,}/)
    .map((part) => part.trim())
    .filter(Boolean)
    .map((part): LetterBlock => {
      const lines = part.split('\n').map((line) => line.trim());
      const items = lines.map((line) => ITEM.exec(line)?.[1]);
      if (items.every((item) => item !== undefined)) return { kind: 'list', items };
      const rows = lines.map((line) => FACT.exec(line));
      if (lines.length > 1 && rows.every((row) => row !== null)) {
        return { kind: 'facts', rows: rows.map((row) => [row[1] ?? '', row[2] ?? ''] as const) };
      }
      return { kind: 'text', text: part };
    });
}

/** Cuts text at its `[[blanks]]`; a blank is given by its label. */
export function letterPieces(
  text: string,
): readonly { readonly text: string; readonly blank: boolean }[] {
  return text
    .split(/(\[\[[^\][\n]{1,80}\]\])/)
    .filter(Boolean)
    .map((part) =>
      part.startsWith('[[') && part.endsWith(']]')
        ? { text: part.slice(2, -2), blank: true }
        : { text: part, blank: false },
    );
}

/** Arabic and Hebrew letters run from the right, whatever language the app is in. */
export const letterDirection = (letter: LetterPayload): 'rtl' | 'ltr' =>
  /[\u0590-\u08ff]/.test(letter.subject + letter.body.slice(0, 80)) ? 'rtl' : 'ltr';

/** What "Copy" puts on the clipboard, for an email or a document. */
export function letterAsText(letter: LetterPayload, date: string, reference: string): string {
  return [
    [date, reference && `Ref: ${reference}`].filter(Boolean).join('\n'),
    letter.to,
    letter.subject,
    letter.body,
    letter.signature,
    letter.acceptance,
  ]
    .map((part) => part.trim())
    .filter(Boolean)
    .join('\n\n');
}
