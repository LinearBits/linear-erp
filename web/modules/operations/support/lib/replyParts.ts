import type { TemplateDefinition, TemplateVariable } from '@linearbits/shared/templates';

export type ReplyPayload = { readonly body: string };
export type ReplyTemplate = TemplateDefinition<ReplyPayload>;

export const REPLY_LIMIT = 10_000;
export const INTERNAL_REPLIES = 'internal';

export const REPLY_PARTS = [
  {
    key: 'body',
    label: 'Reply',
    multiline: true,
    maxLength: REPLY_LIMIT,
    placeholder: 'Hello {{customer}}, thank you for writing to us about “{{subject}}”.',
  },
] as const;

export const REPLY_CATEGORIES = [
  { id: 'first', label: 'First answer' },
  { id: 'ask', label: 'Ask for details' },
  { id: 'orders', label: 'Orders and returns' },
  { id: 'billing', label: 'Payments' },
  { id: 'fix', label: 'Fixes' },
  { id: 'close', label: 'Wrap up' },
  { id: INTERNAL_REPLIES, label: 'Internal notes' },
] as const;

export const customer: TemplateVariable = {
  key: 'customer',
  label: 'Customer name',
  placeholder: 'Mona Adel',
  optional: true,
};
export const ticket: TemplateVariable = {
  key: 'ticket',
  label: 'Ticket number',
  placeholder: 'TKT-000042',
};
export const subject: TemplateVariable = {
  key: 'subject',
  label: 'Ticket subject',
  placeholder: 'Late delivery of my sofa',
};
export const sender: TemplateVariable = {
  key: 'sender',
  label: 'Your name',
  placeholder: 'Omar Said',
  optional: true,
};
export const company: TemplateVariable = {
  key: 'company',
  label: 'Your company',
  placeholder: 'Nile Home Store',
};
export const order: TemplateVariable = {
  key: 'order',
  label: 'Order number',
  placeholder: 'SO-001284',
};
export const date = (
  key: string,
  label: string,
  defaultValue?: string,
  options?: readonly string[],
): TemplateVariable => ({
  key,
  label,
  type: 'date',
  defaultValue,
  options: options?.map((value) => ({ value })),
});
export const answerBy = date('answer_by', 'You answer by', '@today+1b', [
  '@today',
  '@today+1b',
  '@today+2b',
  '@today+5b',
]);

export const REPLY_VARIABLES: readonly TemplateVariable[] = [
  customer,
  ticket,
  subject,
  order,
  answerBy,
  sender,
  company,
];

const HELLO = 'Hello {{customer | default:"there"}},';
const SIGN_OFF = 'Kind regards,\n{{#if sender}}\n{{sender}}\n{{/if}}\n{{company}}';

/** A reply to the customer: greeting and sign-off are the same in all of them. */
export function reply(
  id: string,
  category: string,
  title: string,
  when: string,
  body: string,
  variables: readonly TemplateVariable[] = [],
): ReplyTemplate {
  return {
    id: `reply-${id}`,
    title,
    when,
    category,
    payload: { body: `${HELLO}\n\n${body.trim()}\n\n${SIGN_OFF}` },
    variables: [...variables, customer, sender, company],
  };
}

export function note(
  id: string,
  title: string,
  when: string,
  body: string,
  variables: readonly TemplateVariable[],
): ReplyTemplate {
  return {
    id: `note-${id}`,
    title,
    when,
    category: INTERNAL_REPLIES,
    payload: { body: body.trim() },
    variables,
  };
}
