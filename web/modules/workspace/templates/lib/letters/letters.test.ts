import { describe, expect, it } from 'vitest';
import { checkTemplatePack } from '@erp/components/templates/checkTemplatePack';
import { readerFacts, usualReader } from '../letterFacts';
import { letterAsText, letterBlocks, letterDirection, letterPieces } from '../letterText';
import { LETTERS, letterCaution, needsPay } from './index';
import { LETTER_CATEGORIES } from './letterParts';

describe('letters', () => {
  it('are complete, in a group, and state no fact about a person by default', () => {
    const groups = new Set<string>(LETTER_CATEGORIES.map((group) => group.id));
    expect(LETTERS.length).toBeGreaterThanOrEqual(18);
    expect(checkTemplatePack(LETTERS)).toEqual([]);
    expect(LETTERS.filter((item) => !groups.has(item.category ?? ''))).toEqual([]);
    const defaults = LETTERS.flatMap((item) => item.variables ?? [])
      .filter((variable) => variable.defaultValue)
      .map((variable) => variable.defaultValue);
    expect(defaults.filter((value) => !/^@today/.test(value ?? ''))).toEqual([]);
  });

  it('that are about pay are known, and the ones to check carry a note', () => {
    expect(LETTERS.filter(needsPay).map((item) => item.id)).toEqual([
      'letter-salary-certificate',
      'letter-salary-certificate-ar',
      'letter-salary-change',
    ]);
    expect(letterCaution({ id: 'letter-termination' })).toContain('have it checked');
    expect(letterCaution({ id: 'mine', basedOn: 'letter-termination' })).toContain('checked');
    expect(letterCaution({ id: 'letter-offer' })).toBeNull();
  });
});

describe('readerFacts', () => {
  const employee = {
    id: 'e1',
    full_name: 'Sara Kim',
    employment_type: 'full_time',
    hire_date: '2021-03-01T00:00:00Z',
    salary: 12000,
    city: 'Cairo',
  };

  it('fills pay only for people who may see it', () => {
    const facts = readerFacts('employee', employee, { canSeePay: true, department: 'Sales' });
    expect(facts).toMatchObject({
      employee: 'Sara Kim',
      employment_type: 'Full time',
      start_date: '2021-03-01',
      department: 'Sales',
      address: 'Cairo',
      salary: '12000',
      pay_period: 'month',
    });
    const without = readerFacts('employee', employee, { canSeePay: false });
    expect(Object.keys(without)).not.toContain('salary');
    expect(Object.keys(without)).not.toContain('pay_period');
  });

  it('reads the hourly rate for hourly pay, and an open balance only when there is one', () => {
    expect(
      readerFacts(
        'employee',
        { ...employee, salary_type: 'hourly', hourly_rate: 55 },
        { canSeePay: true },
      ),
    ).toMatchObject({ salary: '55', pay_period: 'hour' });
    const customer = { id: 'c1', full_name: 'Lina Haddad', account_balance: 0 };
    expect(readerFacts('customer', customer, { canSeePay: false })['amount_due']).toBe('');
  });

  it('knows who a letter usually goes to', () => {
    expect(usualReader('customer')).toBe('customer');
    expect(usualReader('leaving')).toBe('employee');
    expect(usualReader('hire', 'letter-offer')).toBe('other');
  });
});

describe('letterBlocks', () => {
  it('finds lists and small tables, and leaves sentences alone', () => {
    const blocks = letterBlocks(
      'Dear Sara,\n\nFirst day: May 3\nHours: 9:00 to 17:00\n\n- one\n- two\n\nWe noticed most: you are fast.',
    );
    expect(blocks.map((block) => block.kind)).toEqual(['text', 'facts', 'list', 'text']);
    expect(blocks[1]).toEqual({
      kind: 'facts',
      rows: [
        ['First day', 'May 3'],
        ['Hours', '9:00 to 17:00'],
      ],
    });
  });

  it('cuts text at its blanks and turns Arabic around', () => {
    expect(letterPieces('From [[First day]] on')).toEqual([
      { text: 'From ', blank: false },
      { text: 'First day', blank: true },
      { text: ' on', blank: false },
    ]);
    const letter = { to: 'A', subject: 'شهادة عمل', body: 'B', signature: '', acceptance: '' };
    expect(letterDirection(letter)).toBe('rtl');
    expect(letterAsText({ ...letter, subject: 'S' }, 'May 3', 'HR-1')).toBe(
      'May 3\nRef: HR-1\n\nA\n\nS\n\nB',
    );
  });
});
