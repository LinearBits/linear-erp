import { describe, expect, it } from 'vitest';
import { PAY_ITEM_COLUMNS, PAY_ITEM_TEMPLATE, readPayItemFile } from './payItemImport';

const csv = (...lines: readonly string[]) => lines.join('\r\n');

describe('readPayItemFile', () => {
  it('reads its own template', () => {
    const file = readPayItemFile(
      csv(PAY_ITEM_COLUMNS.join(','), ...PAY_ITEM_TEMPLATE.map((row) => row.join(','))),
    );
    expect(file.problems).toEqual([]);
    expect(file.rows).toEqual([
      {
        employee: 'E-001',
        name: 'Sales commission',
        kind: 'earning',
        amount: 1250,
        is_taxable: true,
        books_to: '',
        effective_date: '2026-06-25',
        reason: 'May sales',
      },
      {
        employee: 'mona@example.com',
        name: 'Late penalty',
        kind: 'deduction',
        amount: 100,
        is_taxable: false,
        books_to: '',
        effective_date: '2026-06-25',
        reason: '',
      },
    ]);
  });

  it('reads quoted amounts, a byte-order mark, and columns in any order', () => {
    const file = readPayItemFile(
      '\uFEFF' +
        csv('Amount,Employee,Due from,What for', '"1,250.50",E-1,2026-06-01,"Bonus, June"'),
    );
    expect(file.rows[0]).toMatchObject({ amount: 1250.5, name: 'Bonus, June', is_taxable: null });
  });

  it('never reads a decimal comma as a thousands mark', () => {
    const amounts = (typed: string) => {
      const file = readPayItemFile(
        csv('Employee;What for;Amount;Due from', `E-1;Bonus;${typed};2026-06-01`),
      );
      return file.rows[0]?.amount ?? file.problems[0]?.message;
    };
    expect(amounts('1250,00')).toContain('Amount is a number');
    expect(amounts('99,5')).toContain('Amount is a number');
    expect(amounts('1.250,00')).toContain('Amount is a number');
    expect(amounts('12,345,678.90')).toBe(12345678.9);
  });

  it('names each row that cannot be read and keeps none', () => {
    const file = readPayItemFile(
      csv(
        'Employee,What for,Amount,Due from,Effect on pay',
        'E-1,Bonus,100,2026-06-01,add',
        'E-2,,free,1/6/2026,maybe',
      ),
    );
    expect(file.rows).toEqual([]);
    expect(file.problems).toHaveLength(1);
    expect(file.problems[0]?.row).toBe(3);
    expect(file.problems[0]?.message).toContain('Amount is a number');
  });

  it('says which columns are missing', () => {
    expect(readPayItemFile('Employee,Amount\nE-1,5').problems[0]?.message).toBe(
      'The first row must name these columns: What for, Due from.',
    );
    expect(readPayItemFile('Employee,What for,Amount,Due from').problems[0]?.message).toBe(
      'The file has no pay items.',
    );
  });

  it('keeps physical row numbers through blank lines and quoted multiline notes', () => {
    const file = readPayItemFile(
      csv(
        'Employee,What for,Amount,Due from,Notes',
        '',
        'E-1,Bonus,100,2026-06-01,"June',
        'sales"',
        '',
        'E-2,Bonus,50,2026-06-01,June',
      ),
    );
    expect(file.sourceRows).toEqual([3, 6]);
    expect(file.rows[0]?.reason).toBe('June\r\nsales');
  });

  it('rejects impossible dates, duplicate headings, malformed rows and unsupported precision', () => {
    const header = 'Employee,What for,Amount,Due from';
    expect(
      readPayItemFile(csv(header, '', 'E-1,Bonus,1.005,2026-02-30'), 'USD').problems[0],
    ).toEqual({
      row: 3,
      message: 'Use at most 2 decimal places for USD. Due from is a date like 2026-06-25.',
    });
    expect(readPayItemFile(csv(header, 'E-1,Bonus,1.005,2026-06-01'), 'KWD').rows).toHaveLength(1);
    expect(readPayItemFile(csv(header + ',Name', 'E-1,Bonus,20,2026-06-01,Other')).rows).toEqual(
      [],
    );
    expect(readPayItemFile(csv(header, 'E-1,Bonus,20,2026-06-01,Extra')).rows).toEqual([]);
    expect(readPayItemFile(csv(header, 'E-1,"Bonus,20,2026-06-01')).rows).toEqual([]);
  });
});
