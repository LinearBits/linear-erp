import { answerBy, date, reply, subject, ticket, type ReplyTemplate } from './replyParts';

export const FIX_REPLIES: readonly ReplyTemplate[] = [
  reply(
    'fixed',
    'fix',
    'It is fixed',
    'You solved it and want them to check',
    `The problem you wrote to us about, “{{subject}}”, is fixed. {{what_changed}}

Please try it again and tell me if anything is still not right. I will keep {{ticket}} open until {{check_by | date:"full"}}, so there is no hurry.`,
    [
      subject,
      {
        key: 'what_changed',
        label: 'What you did',
        type: 'longText',
        placeholder: 'A setting was wrong after the last update, and we corrected it.',
        help: 'One or two full sentences.',
      },
      ticket,
      date('check_by', 'Keep it open until', '@today+5b', ['@today+3b', '@today+5b', '@today+7b']),
    ],
  ),
  reply(
    'workaround',
    'fix',
    'Use this in the meantime',
    'There is a way around it while you work on the fix',
    `We found the cause of the problem in your ticket {{ticket}} and are working on it. Until it is fixed, you can do this:

{{steps | list}}

I expect the fix by {{answer_by | date:"full"}} and will write to you as soon as it is ready.`,
    [
      ticket,
      {
        key: 'steps',
        label: 'What they can do now',
        type: 'longText',
        placeholder: 'Open the order from the list\nPress Print instead of Email',
        help: 'One step per line.',
      },
      date('answer_by', 'Fixed by', undefined, ['@today+1b', '@today+3b', '@today+1w']),
    ],
  ),
  reply(
    'known-problem',
    'fix',
    'We know about this problem',
    'Many customers report the same thing',
    `Thank you for reporting this. {{problem}} affects other customers too, and our team is working on it now.

The next update comes by {{answer_by | date:"full"}}. You do not need to do anything until then.

I have linked your ticket {{ticket}} to the problem, so you will hear from us when it is over.`,
    [
      {
        key: 'problem',
        label: 'The problem, as the start of a sentence',
        placeholder: 'The delay in confirmation emails',
      },
      answerBy,
      ticket,
    ],
  ),
  reply(
    'how-to',
    'fix',
    'How to do it, step by step',
    'They ask how something works',
    `Here is how to {{task}}:

{{steps}}
{{#if link}}

There is a guide with pictures here: {{link}}
{{/if}}

If you get stuck on a step, tell me its number and I will help you from there.`,
    [
      { key: 'task', label: 'What they want to do', placeholder: 'change your delivery address' },
      {
        key: 'steps',
        label: 'Steps',
        type: 'longText',
        placeholder: '1. Open Your account.\n2. Press Addresses.\n3. Choose Edit.',
      },
      {
        key: 'link',
        label: 'Link to a guide',
        type: 'url',
        placeholder: 'https://example.com/help/address',
        optional: true,
      },
    ],
  ),
  reply(
    'idea-noted',
    'fix',
    'Thank you for the idea',
    'They ask for something you do not offer yet',
    `Thank you for suggesting {{idea}}. We do not offer it today, and I do not want to promise a date.

I have shared it with the people who decide what we do next, together with your reason for asking. If we add it, I will let you know.`,
    [{ key: 'idea', label: 'Their idea', placeholder: 'delivery on Friday evenings' }],
  ),
];
