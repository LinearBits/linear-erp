import { answerBy, date, reply, subject, ticket, type ReplyTemplate } from './replyParts';

export const GENERAL_REPLIES: readonly ReplyTemplate[] = [
  reply(
    'received',
    'first',
    'We have your request',
    'The first answer, before you know the cause',
    `Thank you for writing to us about “{{subject}}”. Your ticket number is {{ticket}}, so please keep it in the subject if you write again.

We are looking into it now. You will hear from me by {{answer_by | date:"full"}}, even if the answer is not ready yet.`,
    [subject, ticket, answerBy],
  ),
  reply(
    'specialist',
    'first',
    'Passed to the right team',
    'Someone else has to answer it',
    `Thank you for the details on {{ticket}}. {{team}} knows this best, so I have passed your request to them with everything you told me. You do not need to explain it again.

They will write to you by {{answer_by | date:"full"}}. If you do not hear from them, answer this message and I will follow up myself.`,
    [
      ticket,
      {
        key: 'team',
        label: 'Team',
        placeholder: 'Our delivery team',
        options: [
          { value: 'Our delivery team' },
          { value: 'Our accounts team' },
          { value: 'Our repair team' },
          { value: 'The store manager' },
        ],
      },
      answerBy,
    ],
  ),
  reply(
    'closed-hours',
    'first',
    'We are closed right now',
    'It came in at night, on a weekend or on a holiday',
    `Thank you for your message. We are closed at the moment and open again on {{open_day | date:"full"}} at {{open_time}}.

Your request {{ticket}} is first in line when we are back.
{{#if urgent_phone}}

If it cannot wait, please call {{urgent_phone}}.
{{/if}}`,
    [
      date('open_day', 'You open again on', '@today+1b'),
      {
        key: 'open_time',
        label: 'Opening time',
        type: 'time',
        placeholder: '09:00',
        remember: true,
      },
      ticket,
      {
        key: 'urgent_phone',
        label: 'Phone for urgent cases',
        type: 'phone',
        placeholder: '+20 100 123 4567',
        optional: true,
        remember: true,
      },
    ],
  ),
  reply(
    'need-details',
    'ask',
    'Ask for a few details',
    'You cannot start without more information',
    `Thank you for getting in touch about “{{subject}}”. To find the cause, I need a little more from you:

{{details | list}}

You can answer this message and attach photos to it. As soon as I have these, I will write back within one working day.`,
    [
      subject,
      {
        key: 'details',
        label: 'What you need',
        type: 'longText',
        placeholder: 'The order number\nA photo of the label\nThe day you noticed it',
        help: 'One per line.',
      },
    ],
  ),
  reply(
    'steps-to-repeat',
    'ask',
    'Ask how it happens',
    'A device, an app or a website does not work',
    `I am sorry {{product}} is not working as it should. Please tell me:

- What you did just before it happened
- What you expected, and what you saw instead
- The exact words of any error message, or a photo of the screen
- Whether it happens every time or only sometimes

With these I can try the same steps here and find what is wrong.`,
    [{ key: 'product', label: 'Product or service', placeholder: 'the card reader' }],
  ),
  reply(
    'confirm-identity',
    'ask',
    'Confirm who is asking',
    'Before you change or share account details',
    `Before I {{request}}, I need to be sure I am talking to the account holder. Please answer from the email address on your account and tell me:

- The full name on the account
- The number of a recent order or invoice

Please do not send a password, a card number or a code. We never ask for those.`,
    [
      {
        key: 'request',
        label: 'What they asked for',
        placeholder: 'change your delivery address',
        options: [
          { value: 'change your delivery address' },
          { value: 'change your email address' },
          { value: 'send you your invoices' },
          { value: 'close your account' },
        ],
      },
    ],
  ),
  reply(
    'sorry-service',
    'close',
    'An apology for poor service',
    'They are right to be unhappy with how they were treated',
    `Thank you for telling us, and I am sorry. {{what_happened}} You should not have had to write to us about it.

I have talked with the team, and {{what_changes}}.
{{#if gesture}}

To make up for the trouble, {{gesture}}.
{{/if}}

If you would like to talk about it, tell me a good time and I will call you.`,
    [
      {
        key: 'what_happened',
        label: 'What went wrong',
        type: 'longText',
        placeholder: 'You waited 40 minutes and nobody told you why.',
        help: 'One full sentence, with no excuses.',
      },
      {
        key: 'what_changes',
        label: 'What you change',
        placeholder: 'we now call customers when a visit runs late',
      },
      {
        key: 'gesture',
        label: 'What you offer',
        placeholder: 'the next delivery is free',
        optional: true,
      },
    ],
  ),
  reply(
    'no-answer',
    'close',
    'Are you still there?',
    'You asked for something and heard nothing back',
    `I wrote to you about “{{subject}}” and have not heard back. Do you still need our help?

If you do, answer this message and we continue where we stopped. If I hear nothing by {{close_on | date:"full"}}, I will close ticket {{ticket}}. You can always write again.`,
    [
      subject,
      date('close_on', 'Close it on', '@today+3b', ['@today+3b', '@today+5b', '@today+7b']),
      ticket,
    ],
  ),
  reply(
    'solved',
    'close',
    'Closing the ticket',
    'It is solved and they agreed',
    `I am glad this is solved. I am closing ticket {{ticket}}, “{{subject}}”, today.

If it comes back, answer this message and I will open it again with everything we wrote.
{{#if feedback_link}}

Did we do well? You can tell us in one minute here: {{feedback_link}}
{{/if}}`,
    [
      subject,
      ticket,
      {
        key: 'feedback_link',
        label: 'Feedback link',
        type: 'url',
        placeholder: 'https://example.com/feedback',
        optional: true,
        remember: true,
      },
    ],
  ),
];
