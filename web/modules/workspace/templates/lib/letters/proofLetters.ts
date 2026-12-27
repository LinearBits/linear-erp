import {
  ask,
  askDay,
  BASIS,
  CONTACT,
  DEPARTMENT,
  EMPLOYEE,
  EMPLOYEE_NUMBER,
  JOB,
  letter,
  pick,
  PAY_PERIOD,
  SALARY,
  STARTED,
  TO_WHOM,
  type Letter,
} from './letterParts';

const NATIONAL_ID = ask('id_number', 'National ID or passport number', 'A1234567', {
  optional: true,
  group: 'Person',
  help: 'Printed only when you fill it in.',
});
const CONTRACT = ask('employment_type', 'Kind of employment', 'Full time', {
  options: [{ value: 'Full time' }, { value: 'Part time' }, { value: 'Fixed-term contract' }],
  group: 'Person',
});
const FACTS =
  'Name: {{employee}}{{#if id_number}}\nID or passport: {{id_number}}{{/if}}{{#if employee_number}}\nEmployee code: {{employee_number}}{{/if}}\nJob title: {{job_title}}{{#if department}}\nDepartment: {{department}}{{/if}}\nEmployed since: {{start_date | date:"full"}}';

export const PROOF_LETTERS: readonly Letter[] = [
  letter(
    'employment-confirmation',
    'proof',
    'Employment confirmation',
    'A landlord, school or office asks if someone works for you',
    {
      to: TO_WHOM,
      subject: 'Confirmation of employment: {{employee}}',
      body: `We confirm that the person named below works for {{company}}.

${FACTS}
Employment: {{employment_type}}

{{employee | first}} is employed with us on the date of this letter.

We give this letter at the employee's request. It does not make {{company}} responsible for any debt or agreement of the employee.

For questions, please contact {{contact_line}}.

Sincerely,`,
    },
    [EMPLOYEE, NATIONAL_ID, EMPLOYEE_NUMBER, JOB, DEPARTMENT, STARTED, CONTRACT, CONTACT],
  ),
  letter(
    'salary-certificate',
    'proof',
    'Salary certificate',
    'A bank or an office asks what someone earns',
    {
      to: '{{addressee | default:"To whom it may concern"}}',
      subject: 'Salary certificate: {{employee}}',
      body: `We certify that the person named below works for {{company}} and receives the salary shown here.

${FACTS}
Salary: {{salary | money}} per {{pay_period}}, {{basis}}{{#if allowances}}
Regular allowances: {{allowances}}{{/if}}

We give this certificate at the employee's request. It describes the salary on the date of this letter and is not a guarantee of future employment or of any debt.

To check this certificate, please contact {{contact_line}}.

Sincerely,`,
    },
    [
      ask('addressee', 'Addressed to', 'National Bank, Maadi branch', { optional: true }),
      EMPLOYEE,
      NATIONAL_ID,
      EMPLOYEE_NUMBER,
      JOB,
      DEPARTMENT,
      STARTED,
      SALARY,
      PAY_PERIOD,
      BASIS,
      ask('allowances', 'Regular allowances', 'Transport 800, housing 2,000', {
        optional: true,
        group: 'Pay',
      }),
      CONTACT,
    ],
  ),
  letter(
    'bank-or-visa',
    'proof',
    'Bank or visa letter',
    'Someone opens an account, asks for a loan or plans a trip',
    {
      to: '{{addressee}}',
      subject:
        '{{#if purpose is "visa"}}Visa application of {{employee}}{{else}}Bank request of {{employee}}{{/if}}',
      body: `To the responsible officer,

{{employee}}{{#if id_number}} (ID or passport {{id_number}}){{/if}} has worked for {{company}} as {{job_title}} since {{start_date | date:"full"}}.
{{#if purpose is "visa"}}

{{employee | first}} plans to travel to {{country}} from {{travel_from | date:"full"}} to {{travel_to | date:"full"}}. We have approved leave for these dates. We expect {{employee | first}} back at work after the trip, and the job stays open.

Travel costs are paid by {{trip_paid_by}}.
{{/if}}
{{#if purpose is "account"}}

{{employee | first}} would like to open an account with you, and we pay salaries by bank transfer.
{{/if}}
{{#if purpose is "loan"}}

{{employee | first}} has told us about a request for a loan with you. This letter confirms employment only. {{company}} does not guarantee the loan.
{{/if}}
{{#if salary}}

The current salary is {{salary | money}} per {{pay_period}}, {{basis}}.
{{/if}}

If you need anything else, please contact {{contact_line}}.

Sincerely,`,
    },
    [
      pick('purpose', 'What is it for?', [
        ['visa', 'Visa'],
        ['account', 'Bank account'],
        ['loan', 'Loan'],
      ]),
      ask('addressee', 'Addressed to', 'Embassy of Italy, Cairo'),
      ask('country', 'Country', 'Italy'),
      askDay('travel_from', 'Trip starts'),
      askDay('travel_to', 'Trip ends'),
      pick('trip_paid_by', 'Who pays for the trip?', [
        ['the employee', 'The employee'],
        ['the company', 'The company'],
      ]),
      EMPLOYEE,
      NATIONAL_ID,
      JOB,
      STARTED,
      { ...SALARY, optional: true, help: 'Leave it empty if they did not ask for it.' },
      PAY_PERIOD,
      BASIS,
      CONTACT,
    ],
  ),
  letter(
    'experience',
    'proof',
    'Experience certificate',
    'Someone has left and needs proof of the years with you',
    {
      to: TO_WHOM,
      subject: 'Experience certificate: {{employee}}',
      body: `This is to certify that {{employee}} worked for {{company}} from {{start_date | date:"full"}} to {{end_date | date:"full"}}.

Last job title: {{job_title}}{{#if department}}
Department: {{department}}{{/if}}
Main duties: {{duties}}
{{#if remark}}

{{remark}}
{{/if}}

We thank {{employee | first}} for the work done here and wish {{employee | first}} success.

Sincerely,`,
    },
    [
      EMPLOYEE,
      JOB,
      DEPARTMENT,
      STARTED,
      askDay('end_date', 'Last working day', { group: 'Person' }),
      ask('duties', 'Main duties', 'daily sales, stock counts, training new staff'),
      ask(
        'remark',
        'A sentence about the work',
        'Sara led a team of six and ran the evening shift.',
        {
          optional: true,
          help: 'Write only what you can stand behind.',
        },
      ),
    ],
  ),
  letter(
    'reference',
    'proof',
    'Reference letter',
    'A new employer asks what someone is like to work with',
    {
      to: '{{addressee | default:"To whom it may concern"}}',
      subject: 'Reference for {{employee}}',
      body: `I am writing about {{employee}}, who worked with me at {{company}} as {{job_title}}. I know this work well because {{how_you_know}}.

{{employee | first}} was strong at {{strength}}. One example: {{example}}.

Colleagues would describe {{employee | first}} as {{manner}}.
{{#if recommend is "strong"}}

I would gladly hire {{employee | first}} again, and I recommend {{employee | first}} without reservation.
{{/if}}
{{#if recommend is "good"}}

I recommend {{employee | first}} for a role of this kind.
{{/if}}

You can reach me at {{contact_line}}.

Sincerely,`,
    },
    [
      ask('addressee', 'Addressed to', 'Hiring team, Delta Stores', { optional: true }),
      EMPLOYEE,
      JOB,
      ask('how_you_know', 'How you know their work', 'I managed the shop team for three years'),
      ask('strength', 'What they were good at', 'keeping calm customers on busy days'),
      ask(
        'example',
        'One real example',
        'when the till system failed, Sara kept the queue moving with paper receipts',
      ),
      ask('manner', 'In two words', 'reliable and kind'),
      pick('recommend', 'How do you end it?', [
        ['good', 'I recommend them'],
        ['strong', 'I would hire them again'],
        ['none', 'Facts only'],
      ]),
      CONTACT,
    ],
  ),
];
