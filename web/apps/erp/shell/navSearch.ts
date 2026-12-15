/** Case and accents folded away, so "resume" finds "Résumé". */
export function fold(text: string): string {
  return text
    .normalize('NFD')
    .replace(/\p{M}+/gu, '')
    .toLowerCase();
}

export const WORD_BREAK = /[\s\-_/&.,]+/;
