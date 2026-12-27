import { templateVariables, type TemplateDefinition } from '@linearbits/shared/templates';
import { ARABIC_LETTERS } from './arabicLetters';
import { BUSINESS_LETTERS } from './businessLetters';
import { HIRING_LETTERS } from './hiringLetters';
import { LEAVING_LETTERS } from './leavingLetters';
import { PAY_KEYS, type Letter } from './letterParts';
import { PROOF_LETTERS } from './proofLetters';
import { WORK_LETTERS } from './workLetters';

export const LETTERS: readonly Letter[] = [
  ...PROOF_LETTERS,
  ...ARABIC_LETTERS,
  ...HIRING_LETTERS,
  ...WORK_LETTERS,
  ...LEAVING_LETTERS,
  ...BUSINESS_LETTERS,
];

/** It makes no sense without an amount of pay, so only people who may see pay get it. */
export const needsPay = (letter: Pick<TemplateDefinition, 'payload' | 'variables'>): boolean =>
  templateVariables(letter).some(
    ({ key, optional }) => (key === 'salary' || key === 'new_salary') && !optional,
  );

export const isPayField = (key: string): boolean => PAY_KEYS.has(key);

const HAVE_IT_CHECKED =
  'This is general wording, not legal advice. Labor rules differ by country: have it checked before you hand it over.';
const CAUTIONS: Readonly<Record<string, string>> = {
  'letter-termination': HAVE_IT_CHECKED,
  'letter-contract-ends': HAVE_IT_CHECKED,
  'letter-warning': HAVE_IT_CHECKED,
  'letter-probation-extended': HAVE_IT_CHECKED,
  'letter-salary-change':
    'Some countries ask for a signed agreement before pay goes down. Have a reduction checked first.',
  'letter-confidentiality':
    'This note is a simple agreement, not a full contract. For large deals, ask a lawyer for one.',
  'letter-payment-demand':
    'Compare the amount and the invoices with the customer’s statement before you send this.',
};

/** What to check first; a letter saved from a built-in one keeps its note. */
export const letterCaution = (letter: {
  readonly id: string;
  readonly basedOn?: string | undefined;
}): string | null => CAUTIONS[letter.id] ?? CAUTIONS[letter.basedOn ?? ''] ?? null;
