export function fold(text: string): string {
  return text
    .normalize('NFD')
    .replace(/\p{M}+/gu, '')
    .toLowerCase();
}

export function matchTerms(query: string, separator = /\s+/) {
  const words = fold(query).split(separator).filter(Boolean);
  return (...labels: string[]) => {
    if (!words.length) return true;
    const text = fold(labels.join(' '));
    return words.every((word) => text.includes(word));
  };
}
