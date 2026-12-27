import {
  ask,
  CONTACT,
  EMPLOYEE,
  JOB,
  letter,
  pick,
  SALARY,
  STARTED,
  type Letter,
} from './letterParts';

const NAME = { ...EMPLOYEE, placeholder: 'سارة كمال', help: 'Write it in Arabic, as on the ID.' };
const TITLE = { ...JOB, placeholder: 'مشرفة وردية' };
const ID = ask('id_number', 'National ID or passport number', '29001011234567', {
  optional: true,
  group: 'Person',
});
const TO = ask('addressee', 'Addressed to', 'البنك الأهلي، فرع المعادي', { optional: true });
const SIGNATURE = '{{signer}}{{#if signer_title}}\n{{signer_title}}{{/if}}\n{{company}}';

/** Dates and amounts stay in figures: names of months would come out in English. */
export const ARABIC_LETTERS: readonly Letter[] = [
  letter(
    'employment-confirmation-ar',
    'proof',
    'شهادة عمل · Employment confirmation in Arabic',
    'An office asks for the proof in Arabic',
    {
      to: '{{addressee | default:"إلى من يهمه الأمر"}}',
      subject: 'شهادة عمل',
      body: `تحية طيبة وبعد،

نشهد نحن {{company}} بأن الموضح بياناته أدناه يعمل لدينا حتى تاريخ هذا الخطاب.

الاسم: {{employee}}{{#if id_number}}
رقم الهوية أو جواز السفر: {{id_number}}{{/if}}
الوظيفة: {{job_title}}
تاريخ بدء العمل: {{start_date | date:"iso"}}

أُعطيت هذه الشهادة بناءً على طلب صاحبها، دون أدنى مسؤولية على الشركة تجاه حقوق الغير.

للاستفسار: {{contact_line}}

وتفضلوا بقبول فائق الاحترام،`,
      signature: SIGNATURE,
    },
    [TO, NAME, ID, TITLE, STARTED, CONTACT],
  ),
  letter(
    'salary-certificate-ar',
    'proof',
    'شهادة راتب · Salary certificate in Arabic',
    'A bank asks for the salary in Arabic',
    {
      to: '{{addressee | default:"إلى من يهمه الأمر"}}',
      subject: 'شهادة راتب',
      body: `تحية طيبة وبعد،

نشهد نحن {{company}} بأن الموضح بياناته أدناه يعمل لدينا ويتقاضى الراتب المبين.

الاسم: {{employee}}{{#if id_number}}
رقم الهوية أو جواز السفر: {{id_number}}{{/if}}
الوظيفة: {{job_title}}
تاريخ بدء العمل: {{start_date | date:"iso"}}
الراتب {{pay_period}}: {{salary | money}} {{basis}}

أُعطيت هذه الشهادة بناءً على طلب صاحبها، وهي تبين الراتب في تاريخ هذا الخطاب، دون أدنى مسؤولية على الشركة تجاه حقوق الغير.

للتحقق من هذه الشهادة: {{contact_line}}

وتفضلوا بقبول فائق الاحترام،`,
      signature: SIGNATURE,
    },
    [
      TO,
      NAME,
      ID,
      TITLE,
      STARTED,
      SALARY,
      pick(
        'pay_period',
        'Paid by',
        [
          ['الشهري', 'Month'],
          ['السنوي', 'Year'],
        ],
        { sources: ['pay_period_ar'], group: 'Pay' },
      ),
      pick(
        'basis',
        'This amount is',
        [
          ['قبل الضرائب والاستقطاعات', 'Before tax and deductions'],
          ['بعد الضرائب والاستقطاعات', 'After tax and deductions'],
        ],
        { group: 'Pay' },
      ),
      CONTACT,
    ],
  ),
];
