import { answerBy, customer, date, note, ticket, type ReplyTemplate } from './replyParts';

export const INTERNAL_NOTES: readonly ReplyTemplate[] = [
  note(
    'handover',
    'Hand over to a colleague',
    'Somebody else continues from here',
    `Handing {{ticket}} to {{colleague}}.

What the customer wants: {{wants}}
What is done: {{done}}
What is next: {{next}}
Promised to the customer: an answer by {{answer_by | date:"full"}}`,
    [
      ticket,
      { key: 'colleague', label: 'Colleague', placeholder: 'Sara' },
      { key: 'wants', label: 'What the customer wants', placeholder: 'A replacement lamp' },
      {
        key: 'done',
        label: 'What is done',
        type: 'longText',
        placeholder: 'Checked the photo and the order. The lamp was broken on arrival.',
      },
      { key: 'next', label: 'What is next', placeholder: 'Send a new lamp from the main store' },
      answerBy,
    ],
  ),
  note(
    'phone-call',
    'Notes from a call',
    'You talked to the customer on the phone',
    `Called {{customer | default:"the customer"}} on {{call_date | date:"full"}}.

What they said: {{said}}
What we agreed: {{agreed}}
Follow-up: {{follow_up}}`,
    [
      customer,
      date('call_date', 'Day of the call', '@today', ['@today', '@today-1d']),
      {
        key: 'said',
        label: 'What they said',
        type: 'longText',
        placeholder: 'The driver came at 18:00, when the shop was closed.',
      },
      { key: 'agreed', label: 'What you agreed', placeholder: 'Deliver again before 16:00' },
      { key: 'follow_up', label: 'Follow-up', placeholder: 'Call the driver tomorrow at 09:00' },
    ],
  ),
  note(
    'escalate',
    'Ask for help from a manager',
    'You cannot solve it alone',
    `{{ticket}} needs a decision from {{who}}.

The problem: {{problem}}
What I tried: {{tried}}
What it costs the customer: {{impact}}
What I suggest: {{suggestion}}
Decision needed by {{answer_by | date:"full"}}`,
    [
      ticket,
      { key: 'who', label: 'Who decides', placeholder: 'the store manager' },
      {
        key: 'problem',
        label: 'The problem',
        type: 'longText',
        placeholder: 'The customer was given a wrong price on the phone.',
      },
      { key: 'tried', label: 'What you tried', placeholder: 'Offered 10 percent off' },
      {
        key: 'impact',
        label: 'What it costs the customer',
        placeholder: 'They cannot open on Monday',
      },
      { key: 'suggestion', label: 'What you suggest', placeholder: 'Honor the quoted price once' },
      answerBy,
    ],
  ),
];
