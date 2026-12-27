import type { TemplateDefinition, TemplateVariable } from '@linearbits/shared/templates';

export type LetterPayload = {
  readonly to: string;
  readonly subject: string;
  readonly body: string;
  readonly signature: string;
  readonly acceptance: string;
};
export type Letter = TemplateDefinition<LetterPayload>;

export const LETTER_PARTS = [
  {
    key: 'to',
    label: 'Addressed to',
    multiline: true,
    optional: true,
    placeholder: '{{employee}}\n12 Garden Street, Cairo',
  },
  { key: 'subject', label: 'Subject', maxLength: 160, placeholder: 'Your new role' },
  {
    key: 'body',
    label: 'Letter',
    multiline: true,
    placeholder: 'Dear {{employee | first}},\n\nWe are pleased to tell you that {{news}}.',
  },
  {
    key: 'signature',
    label: 'Signed by',
    multiline: true,
    optional: true,
    placeholder: '{{signer}}\n{{signer_title}}\n{{company}}',
  },
  {
    key: 'acceptance',
    label: 'For the other side to sign',
    multiline: true,
    optional: true,
    placeholder: 'I have read this letter and I agree with it.',
  },
] as const;

export const LETTER_CATEGORIES = [
  { id: 'proof', label: 'Certificates' },
  { id: 'hire', label: 'Hiring and probation' },
  { id: 'work', label: 'At work' },
  { id: 'leaving', label: 'Leaving' },
  { id: 'customer', label: 'Customers' },
  { id: 'supplier', label: 'Suppliers' },
  { id: 'general', label: 'Anyone' },
] as const;
export type LetterCategory = (typeof LETTER_CATEGORIES)[number]['id'];

/** Answers only people who may see pay are asked for. */
export const PAY_KEYS: ReadonlySet<string> = new Set([
  'salary',
  'new_salary',
  'pay_period',
  'basis',
  'allowances',
]);

type Extra = Partial<Omit<TemplateVariable, 'key' | 'label'>>;
export const ask = (
  key: string,
  label: string,
  placeholder: string,
  extra: Extra = {},
): TemplateVariable => ({ key, label, placeholder, ...extra });
export const askDay = (key: string, label: string, extra: Extra = {}): TemplateVariable => ({
  key,
  label,
  type: 'date',
  ...extra,
});
export const askMoney = (key: string, label: string, extra: Extra = {}): TemplateVariable => ({
  key,
  label,
  type: 'money',
  placeholder: '12000',
  ...extra,
});
export const pick = (
  key: string,
  label: string,
  options: readonly (readonly [value: string, label: string])[],
  extra: Extra = {},
): TemplateVariable => ({
  key,
  label,
  type: 'choice',
  optional: false,
  options: options.map(([value, text]) => ({ value, label: text })),
  ...extra,
});
export const values = (...items: readonly string[]) => items.map((value) => ({ value }));

export const EMPLOYEE = ask('employee', 'Employee name', 'Sara Kim', { group: 'Person' });
export const JOB = ask('job_title', 'Job title', 'Shift supervisor', { group: 'Person' });
export const DEPARTMENT = ask('department', 'Department', 'Operations', {
  optional: true,
  group: 'Person',
});
export const EMPLOYEE_NUMBER = ask('employee_number', 'Employee code', 'E-0142', {
  optional: true,
  group: 'Person',
});
export const STARTED = askDay('start_date', 'Works here since', { group: 'Person' });
export const SALARY = askMoney('salary', 'Salary', { group: 'Pay' });
export const PAY_PERIOD = pick(
  'pay_period',
  'Paid by',
  [
    ['month', 'Month'],
    ['year', 'Year'],
    ['hour', 'Hour'],
  ],
  { group: 'Pay' },
);
export const BASIS = pick(
  'basis',
  'This amount is',
  [
    ['before tax and deductions', 'Before tax and deductions'],
    ['after tax and deductions', 'After tax and deductions'],
  ],
  { group: 'Pay' },
);
export const COMPANY = ask('company', 'Company', 'Nile Home Store', { group: 'Signature' });
export const SIGNER = ask('signer', 'Who signs', 'Mona Adel', {
  sources: ['signer', 'sender'],
  remember: true,
  group: 'Signature',
});
export const SIGNER_TITLE = ask('signer_title', 'Their job title', 'Human resources manager', {
  remember: true,
  optional: true,
  group: 'Signature',
});
export const CONTACT = ask('contact_line', 'Phone or email for questions', 'hr@nilehome.example', {
  remember: true,
  sources: ['contact_line', 'company_email', 'company_phone'],
  group: 'Signature',
});
export const ADDRESS = ask('address', 'Their address', '12 Garden Street, Cairo', {
  optional: true,
  group: 'Person',
});

export const SIGNED: readonly TemplateVariable[] = [SIGNER, SIGNER_TITLE, COMPANY];
export const SIGNATURE = '{{signer}}{{#if signer_title}}\n{{signer_title}}{{/if}}\n{{company}}';
export const TO_EMPLOYEE =
  '{{employee}}{{#if job_title}}\n{{job_title}}{{/if}}{{#if department}}\n{{department}}{{/if}}';
export const TO_WHOM = 'To whom it may concern';

/** What the letter form offers when a person writes their own. */
export const LETTER_VARIABLES: readonly TemplateVariable[] = [
  EMPLOYEE,
  JOB,
  DEPARTMENT,
  EMPLOYEE_NUMBER,
  STARTED,
  ask('customer', 'Customer name', 'Lina Haddad', { group: 'Person' }),
  ask('supplier', 'Supplier name', 'Delta Packaging', { group: 'Person' }),
  ask('contact', 'Contact person', 'Karim Said', { group: 'Person' }),
  ADDRESS,
  ...SIGNED,
  CONTACT,
];

export function letter(
  id: string,
  category: LetterCategory,
  title: string,
  when: string,
  payload: Partial<LetterPayload> & Pick<LetterPayload, 'subject' | 'body'>,
  variables: readonly TemplateVariable[],
): Letter {
  return {
    id: `letter-${id}`,
    title,
    when,
    category,
    payload: { to: '', signature: SIGNATURE, acceptance: '', ...payload },
    variables: [...variables, ...SIGNED],
  };
}
