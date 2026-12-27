import {
  ask,
  askDay,
  CONTACT,
  DEPARTMENT,
  EMPLOYEE,
  JOB,
  letter,
  pick,
  STARTED,
  TO_EMPLOYEE,
  values,
  type Letter,
} from './letterParts';

const LAST_DAY = askDay('end_date', 'Last working day');
const RETURNS = ask('returns', 'To give back', 'the shop keys, the phone and the uniform', {
  optional: true,
});
const FINAL_PAY = askDay('final_pay', 'Final pay on');

export const LEAVING_LETTERS: readonly Letter[] = [
  letter(
    'resignation-accepted',
    'leaving',
    'Resignation accepted',
    'Someone resigned and you confirm the dates',
    {
      to: TO_EMPLOYEE,
      subject: 'We have received your resignation',
      body: `Dear {{employee | first}},

We received your resignation on {{received_on | date:"full"}} and we accept it. We are sorry to see you go.

Your last working day: {{end_date | date:"full"}}
Unused leave: {{unused_leave}}
Final pay: {{final_pay | date:"full"}}

Before you leave, please hand over your work to {{handover}}.{{#if returns}} Please also give back {{returns}}.{{/if}}

You will get your experience certificate with the final pay. If you need anything else, contact {{contact_line}}.

Thank you for your work with us. We wish you all the best.

Sincerely,`,
    },
    [
      EMPLOYEE,
      JOB,
      DEPARTMENT,
      askDay('received_on', 'Resignation received on'),
      LAST_DAY,
      ask('unused_leave', 'Unused leave', '6 days, paid with your final pay', {
        options: values('None', 'Taken before the last day', 'Paid with your final pay'),
      }),
      FINAL_PAY,
      ask('handover', 'Hand over to', 'Omar'),
      RETURNS,
      CONTACT,
    ],
  ),
  letter(
    'termination',
    'leaving',
    'End of employment',
    'You end the contract and state the facts',
    {
      to: TO_EMPLOYEE,
      subject: 'End of your employment with {{company}}',
      body: `Dear {{employee | first}},

We are writing to tell you that your employment as {{job_title}} ends on {{end_date | date:"full"}}.

The reason: {{reason}}.

Notice period: {{notice}}
Last working day: {{end_date | date:"full"}}
Unused leave: {{unused_leave}}
Final pay: {{final_pay | date:"full"}}

{{#if returns}}
Please give back {{returns}} on or before your last working day.

{{/if}}
You will receive a certificate that shows your job and your dates with us.

You may ask us to look at this decision again. Contact {{contact_line}} by {{appeal_by | date:"full"}}.

Sincerely,`,
      acceptance:
        'I have received this letter. My signature does not mean that I agree with it.\n\n{{employee}}',
    },
    [
      EMPLOYEE,
      JOB,
      DEPARTMENT,
      LAST_DAY,
      ask('reason', 'The reason, in one neutral sentence', 'the Zamalek branch is closing', {
        help: 'State the fact. Leave out opinions about the person.',
      }),
      ask('notice', 'Notice period', '30 days, as in your contract'),
      ask('unused_leave', 'Unused leave', '6 days, paid with your final pay', {
        options: values('None', 'Taken before the last day', 'Paid with your final pay'),
      }),
      FINAL_PAY,
      RETURNS,
      askDay('appeal_by', 'They can ask for a review until', { defaultValue: '@today+10b' }),
      CONTACT,
    ],
  ),
  letter(
    'contract-ends',
    'leaving',
    'Contract will not be renewed',
    'A fixed-term contract ends on its date',
    {
      to: TO_EMPLOYEE,
      subject: 'Your contract ends on {{end_date | date:"full"}}',
      body: `Dear {{employee | first}},

Your contract as {{job_title}} started on {{start_date | date:"full"}} and ends on {{end_date | date:"full"}}, as we agreed at the start. We will not renew it.

{{#if reason}}
The reason: {{reason}}.

{{/if}}
Your last pay, with any unused leave, comes on {{final_pay | date:"full"}}.{{#if returns}} Please give back {{returns}} before you leave.{{/if}}

If a reference would help you, ask us.{{#if future is "yes"}} We would also be happy to hear from you when a new job opens here.{{/if}}

Thank you for your work with us.

Sincerely,`,
    },
    [
      EMPLOYEE,
      JOB,
      DEPARTMENT,
      STARTED,
      askDay('end_date', 'Contract ends'),
      ask('reason', 'The reason', 'the project is finished', { optional: true }),
      FINAL_PAY,
      RETURNS,
      pick('future', 'Would you hire them again?', [
        ['no', 'Do not say'],
        ['yes', 'Yes, invite them to apply'],
      ]),
    ],
  ),
];
