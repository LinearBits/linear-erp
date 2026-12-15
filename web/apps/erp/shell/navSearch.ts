/** Case and accents folded away, so "resume" finds "Résumé". */
export function fold(text: string): string {
  return text
    .normalize('NFD')
    .replace(/\p{M}+/gu, '')
    .toLowerCase();
}

export const WORD_BREAK = /[\s\-_/&.,]+/;

export function matchNavQuery(query: string) {
  const words = fold(query).split(WORD_BREAK).filter(Boolean);
  return (...labels: string[]) => {
    const title = fold(labels.join(' '));
    return words.every((word) => title.includes(word));
  };
}
