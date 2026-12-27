import {
  ask,
  ADDRESS,
  askDay,
  BASIS,
  CONTACT,
  DEPARTMENT,
  EMPLOYEE,
  JOB,
  letter,
  pick,
  PAY_PERIOD,
  SALARY,
  STARTED,
  TO_EMPLOYEE,
  values,
  type Letter,
} from './letterParts';

const CANDIDATE = ask('employee', 'Name', 'Sara Kim', {
  sources: ['employee', 'person'],
  group: 'Person',
});
const MANAGER = ask('manager', 'Reports to', 'Omar Fathy', { group: 'Person' });

export const HIRING_LETTERS: readonly Letter[] = [
  letter(
    'offer',
    'hire',
    'Job offer',
    'You chose someone and want them to say yes',
    {
      to: '{{employee}}{{#if address}}\n{{address}}{{/if}}',
      subject: 'Your offer: {{job_title}} at {{company}}',
      body: `Dear {{employee | first}},

Thank you for the time you spent with us. We are happy to offer you the job of {{job_title}} at {{company}}.

Job title: {{job_title}}{{#if department}}
Department: {{department}}{{/if}}
Reports to: {{manager}}
First day: {{first_day | date:"full"}}
Place of work: {{place}}
Hours: {{hours}}{{#if salary}}
Starting salary: {{salary | money}} per {{pay_period}}, {{basis}}{{/if}}
Paid leave: {{leave_days}} days a year
Probation: {{probation}}
{{#if benefits}}

You also get {{benefits}}.
{{/if}}

This offer depends on {{conditions}}. Your contract will hold the full terms.

To accept, sign below and send this letter back by {{reply_by | date:"full"}}. If something is not clear, contact {{contact_line}} first. We would rather talk than have you guess.

We look forward to working with you.

Sincerely,`,
      acceptance:
        'I accept this offer and will start on {{first_day | date:"full"}}.\n\n{{employee}}',
    },
    [
      CANDIDATE,
      ADDRESS,
      JOB,
      DEPARTMENT,
      MANAGER,
      askDay('first_day', 'First day'),
      ask('place', 'Place of work', 'Maadi shop, 15 Road 9'),
      ask('hours', 'Hours', '48 hours a week, Saturday to Thursday'),
      { ...SALARY, optional: true },
      PAY_PERIOD,
      BASIS,
      ask('leave_days', 'Paid leave days a year', '21', { type: 'number' }),
      ask('probation', 'Probation', '3 months', { options: values('None', '1 month', '3 months') }),
      ask('benefits', 'Extras', 'health insurance and a staff discount of 15%', { optional: true }),
      ask('conditions', 'Depends on', 'your papers and references', {
        options: values('your papers', 'your papers and references', 'a medical check'),
      }),
      askDay('reply_by', 'Answer by', { defaultValue: '@today+5b' }),
      CONTACT,
    ],
  ),
  letter(
    'probation-passed',
    'hire',
    'Probation passed',
    'The trial period went well and the job is permanent',
    {
      to: TO_EMPLOYEE,
      subject: 'You passed your probation',
      body: `Dear {{employee | first}},

Your probation has ended, and we are happy to confirm you in your job as {{job_title}} from {{confirmed_from | date:"full"}}.

What we noticed most: {{went_well}}.
{{#if next_goal}}

For the next months, we would like you to work on this: {{next_goal}}.
{{/if}}

Your pay, hours and other terms stay the same{{#if changes}}, except for this: {{changes}}{{/if}}.

Thank you for the good start. We are glad you are here.

Sincerely,`,
    },
    [
      EMPLOYEE,
      JOB,
      DEPARTMENT,
      askDay('confirmed_from', 'Permanent from', { sources: ['confirmed_from', 'probation_end'] }),
      ask('went_well', 'What went well', 'you learned the stock system in two weeks'),
      ask('next_goal', 'Next goal', 'lead the morning opening on your own', { optional: true }),
      ask('changes', 'What changes now', 'you join the health insurance plan', { optional: true }),
    ],
  ),
  letter(
    'probation-extended',
    'hire',
    'Probation extended',
    'You need more time before you decide',
    {
      to: TO_EMPLOYEE,
      subject: 'Your probation continues until {{new_end | date:"full"}}',
      body: `Dear {{employee | first}},

Your probation was due to end on {{probation_end | date:"full"}}. We have decided to continue it until {{new_end | date:"full"}}.

We want to be open about the reason: {{reason}}.

By the new date we need to see:

- {{goal_one}}{{#if goal_two}}
- {{goal_two}}{{/if}}

To help you, {{support}}. We will meet on {{check_in | date:"full"}} to look at the progress together.

Your pay and other terms stay the same during this time. If you see this differently, please tell us. We want to hear it.

Sincerely,`,
      acceptance: 'I have received this letter and we have talked about it.\n\n{{employee}}',
    },
    [
      EMPLOYEE,
      JOB,
      DEPARTMENT,
      askDay('probation_end', 'Probation was to end on'),
      askDay('new_end', 'New end'),
      ask('reason', 'The reason', 'the closing count was wrong on six evenings in November'),
      ask('goal_one', 'First goal', 'the closing count matches on every evening shift'),
      ask('goal_two', 'Second goal', 'new deliveries are booked in on the same day', {
        optional: true,
      }),
      ask('support', 'How you help', 'Omar will close with you during the first two weeks'),
      askDay('check_in', 'Meeting to look at progress', { defaultValue: '@today+10b' }),
    ],
  ),
  letter(
    'contract-renewal',
    'hire',
    'Contract renewal',
    'A fixed-term contract ends and you want to continue',
    {
      to: TO_EMPLOYEE,
      subject: 'We would like to renew your contract',
      body: `Dear {{employee | first}},

Your contract as {{job_title}} ends on {{contract_end | date:"full"}}. We are happy with your work and would like to continue.

New contract starts: {{renewal_start | date:"full"}}
Length: {{length}}
Terms: {{#if terms is "same"}}The same as now{{else}}{{new_terms}}{{/if}}

You have been with us since {{start_date | date:"full"}}, and that time still counts.

Please sign below and return this letter by {{reply_by | date:"full"}}. If you do not wish to continue, tell us by the same date so we can plan together.

Sincerely,`,
      acceptance: 'I would like to renew my contract on these terms.\n\n{{employee}}',
    },
    [
      EMPLOYEE,
      JOB,
      DEPARTMENT,
      STARTED,
      askDay('contract_end', 'Contract ends'),
      askDay('renewal_start', 'New contract starts'),
      ask('length', 'Length', '12 months', {
        options: values('6 months', '12 months', 'No end date'),
      }),
      pick('terms', 'Terms', [
        ['same', 'The same as now'],
        ['new', 'Something changes'],
      ]),
      ask('new_terms', 'What changes', 'Five more days of paid leave a year'),
      askDay('reply_by', 'Answer by', { defaultValue: '@today+5b' }),
    ],
  ),
];
