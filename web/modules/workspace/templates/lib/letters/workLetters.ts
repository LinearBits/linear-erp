import {
  ask,
  askDay,
  askMoney,
  BASIS,
  CONTACT,
  DEPARTMENT,
  EMPLOYEE,
  JOB,
  letter,
  pick,
  PAY_PERIOD,
  STARTED,
  TO_EMPLOYEE,
  values,
  type Letter,
} from './letterParts';

const NEW_SALARY = askMoney('new_salary', 'New salary', { placeholder: '15000', group: 'Pay' });
const LEAVE_KIND = ask('leave_kind', 'Kind of leave', 'Annual leave', {
  options: values('Annual leave', 'Sick leave', 'Unpaid leave', 'Parental leave'),
});
const LEAVE_FROM = askDay('leave_from', 'Leave starts');
const LEAVE_TO = askDay('leave_to', 'Leave ends');

export const WORK_LETTERS: readonly Letter[] = [
  letter(
    'promotion',
    'work',
    'Promotion',
    'Someone moves up to a bigger role',
    {
      to: TO_EMPLOYEE,
      subject: 'Your promotion to {{new_title}}',
      body: `Dear {{employee | first}},

Congratulations. From {{effective | date:"full"}} you will be our {{new_title}}.

You earned this. {{reason}}.

New job title: {{new_title}}
Starts: {{effective | date:"full"}}
Reports to: {{manager}}{{#if new_salary}}
New salary: {{new_salary | money}} per {{pay_period}}, {{basis}}{{/if}}

In the new role you will {{duties}}. {{handover}} will help you with the first weeks.

All other terms of your contract stay the same. Thank you for your work so far. We look forward to what comes next.

Sincerely,`,
      acceptance: 'I accept the new role on these terms.\n\n{{employee}}',
    },
    [
      EMPLOYEE,
      JOB,
      DEPARTMENT,
      ask('new_title', 'New job title', 'Shop manager'),
      askDay('effective', 'Starts on'),
      ask(
        'reason',
        'Why they earned it',
        'You kept the shop running during the move, and sales grew',
      ),
      ask('manager', 'Reports to', 'Omar Fathy'),
      ask('duties', 'What they will do', 'lead a team of eight and plan the weekly orders'),
      ask('handover', 'Who helps at the start', 'Omar'),
      { ...NEW_SALARY, optional: true },
      PAY_PERIOD,
      BASIS,
    ],
  ),
  letter(
    'salary-change',
    'work',
    'Salary change',
    'The yearly review, a raise or a new pay scale',
    {
      to: TO_EMPLOYEE,
      subject: 'Your salary from {{effective | date:"full"}}',
      body: `Dear {{employee | first}},

We have reviewed your pay. From {{effective | date:"full"}} your salary changes as follows.

Salary until now: {{salary | money}} per {{pay_period}}
New salary: {{new_salary | money}} per {{pay_period}}
First payment at the new rate: {{first_payment | date:"full"}}

The reason for the change: {{reason}}.

Both amounts are {{basis}}. All other terms of your contract stay the same.

Please keep this letter private. If something does not look right, talk to {{contact_line}}.

Sincerely,`,
    },
    [
      EMPLOYEE,
      JOB,
      DEPARTMENT,
      askDay('effective', 'New salary from'),
      askMoney('salary', 'Salary until now', { group: 'Pay' }),
      NEW_SALARY,
      PAY_PERIOD,
      BASIS,
      askDay('first_payment', 'First payment at the new rate'),
      ask('reason', 'The reason', 'your good results this year', {
        options: values('your good results this year', 'the yearly pay review', 'your new duties'),
      }),
      CONTACT,
    ],
  ),
  letter(
    'warning',
    'work',
    'Written warning',
    'A talk did not help and it must be on paper',
    {
      to: TO_EMPLOYEE,
      subject: '{{level}}',
      body: `Dear {{employee | first}},

This is a {{level | lower}} about {{topic}}.

What happened: {{facts}}
When: {{happened_on | date:"full"}}
What we agreed before: {{earlier_talk}}

What must change: {{expected}}. This must happen by {{change_by | date:"full"}}.

We want you to succeed. {{support}}.

If this does not change, the next step can be {{next_step}}.

You have the right to answer. You can add your own statement by {{answer_by | date:"full"}}, and we will keep it with this letter.

Sincerely,`,
      acceptance:
        'I have received this letter. My signature does not mean that I agree with it.\n\n{{employee}}',
    },
    [
      EMPLOYEE,
      JOB,
      DEPARTMENT,
      pick('level', 'Which warning', [
        ['First written warning', 'First'],
        ['Second written warning', 'Second'],
        ['Final written warning', 'Final'],
      ]),
      ask('topic', 'What it is about', 'late arrival at work'),
      ask('facts', 'The facts, without opinions', 'You arrived 40 minutes late on four mornings', {
        help: 'Write only what you saw or can show.',
      }),
      askDay('happened_on', 'Date it happened'),
      ask('earlier_talk', 'What you said before', 'We talked about this on November 14'),
      ask('expected', 'What must change', 'You start every shift on time'),
      askDay('change_by', 'By when', { defaultValue: '@today+2w' }),
      ask(
        'support',
        'How you help',
        'If the bus is the problem, tell us and we will look at your shift',
      ),
      ask('next_step', 'The next step', 'a final written warning', {
        options: values(
          'a second written warning',
          'a final written warning',
          'the end of employment',
        ),
      }),
      askDay('answer_by', 'They can answer by', { defaultValue: '@today+5b' }),
    ],
  ),
  letter(
    'leave-approved',
    'work',
    'Leave approved',
    'Someone needs their leave on paper',
    {
      to: TO_EMPLOYEE,
      subject: 'Your leave is approved',
      body: `Dear {{employee | first}},

Your leave is approved.

Kind of leave: {{leave_kind}}
First day off: {{leave_from | date:"full"}}
Last day off: {{leave_to | date:"full"}}
Back at work: {{back_on | date:"full"}}

{{cover}} will cover your work. Please hand over anything urgent before you go.

{{#if note}}
{{note}}

{{/if}}
Enjoy your time away.

Sincerely,`,
    },
    [
      EMPLOYEE,
      JOB,
      DEPARTMENT,
      LEAVE_KIND,
      LEAVE_FROM,
      LEAVE_TO,
      askDay('back_on', 'Back at work'),
      ask('cover', 'Who covers', 'Hany'),
      ask('note', 'Anything else', 'Please return the shop keys to Omar on your last day.', {
        optional: true,
      }),
    ],
  ),
  letter(
    'leave-declined',
    'work',
    'Leave declined',
    'The dates do not work and you want to stay fair',
    {
      to: TO_EMPLOYEE,
      subject: 'Your leave request for {{leave_from | date:"full"}}',
      body: `Dear {{employee | first}},

Thank you for asking early. We cannot approve your {{leave_kind | lower}} from {{leave_from | date:"full"}} to {{leave_to | date:"full"}}.

The reason: {{reason}}.

We know you were counting on these days. {{alternative}}.

Your leave balance does not change. If these dates are important for a reason we do not know, please talk to {{contact_line}} by {{talk_by | date:"full"}} and we will look again.

Sincerely,`,
    },
    [
      EMPLOYEE,
      JOB,
      DEPARTMENT,
      LEAVE_KIND,
      LEAVE_FROM,
      LEAVE_TO,
      ask('reason', 'The reason', 'two people in your team are already away that week'),
      ask('alternative', 'What you can offer', 'You can take the week before or the week after'),
      askDay('talk_by', 'Talk to us by', { defaultValue: '@today+3b' }),
      CONTACT,
    ],
  ),
  letter(
    'new-hours-or-place',
    'work',
    'New hours or workplace',
    'A shift, a branch or a team changes',
    {
      to: TO_EMPLOYEE,
      subject: 'A change to your {{what}}',
      body: `Dear {{employee | first}},

From {{effective | date:"full"}} your {{what}} will change.

Until now: {{before}}
New: {{after}}

We are making this change because {{reason}}.

Your job title and your pay stay the same. If this is hard for you, tell {{contact_line}} by {{talk_by | date:"full"}}. We will try to find a way that works for both sides.

Sincerely,`,
      acceptance: 'I have read this letter and I agree with the change.\n\n{{employee}}',
    },
    [
      EMPLOYEE,
      JOB,
      DEPARTMENT,
      pick('what', 'What changes', [
        ['working hours', 'Hours'],
        ['place of work', 'Place'],
        ['team', 'Team'],
      ]),
      askDay('effective', 'From'),
      ask('before', 'Until now', 'Saturday to Thursday, 10:00 to 18:00'),
      ask('after', 'New', 'Saturday to Thursday, 14:00 to 22:00'),
      ask('reason', 'Why', 'most customers now visit in the evening'),
      askDay('talk_by', 'Talk to us by', { defaultValue: '@today+5b' }),
      CONTACT,
    ],
  ),
  letter(
    'recognition',
    'work',
    'Thank you and recognition',
    'A work anniversary or something done very well',
    {
      to: TO_EMPLOYEE,
      subject:
        '{{#if occasion is "years"}}Thank you for {{years}} years{{else}}Thank you, {{employee | first}}{{/if}}',
      body: `Dear {{employee | first}},

{{#if occasion is "years"}}
You joined {{company}} on {{start_date | date:"full"}}. That makes {{years}} years, and we want to say thank you on paper.

{{/if}}
{{what_they_did}}. {{difference}}.

People here noticed, and so did I.
{{#if gift}}

As a small thank you, {{gift}}.
{{/if}}

I am glad you are part of the team.

With thanks,`,
    },
    [
      EMPLOYEE,
      JOB,
      DEPARTMENT,
      pick('occasion', 'What is it for?', [
        ['deed', 'Something they did'],
        ['years', 'Years with you'],
      ]),
      ask('years', 'How many years', '5', { type: 'number' }),
      STARTED,
      ask('what_they_did', 'What they did', 'You stayed two evenings to finish the yearly count'),
      ask('difference', 'What it changed', 'We opened on time, and the numbers were right'),
      ask('gift', 'A gift or a day off', 'you have an extra day off this month', {
        optional: true,
      }),
    ],
  ),
];
