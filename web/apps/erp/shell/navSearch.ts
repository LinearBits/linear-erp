import { matchTerms } from '@erp/kit/termSearch';

export { fold } from '@erp/kit/termSearch';

export const WORD_BREAK = /[\s\-_/&.,]+/;

export function matchNavQuery(query: string) {
  return matchTerms(query, WORD_BREAK);
}
