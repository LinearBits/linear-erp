import { describe, expect, it } from 'vitest';
import { conditionExpression, withUsedFields, writeCondition } from './conditionExpression';
import {
  comparisonsFor,
  conditionWords,
  isLineComplete,
  type ConditionLine,
  type ConditionList,
} from './conditions';
import { parseCondition, readCondition } from './conditionText';
import type { FieldChoice } from './recordFields';

const all = (...lines: ConditionLine[]): ConditionList => ({ source: '', match: 'all', lines });
const any = (...lines: ConditionLine[]): ConditionList => ({ source: '', match: 'any', lines });
const fixed = (value: string | number | boolean) => ({ from: 'fixed', value }) as const;

const TOTAL: ConditionLine = {
  field: 'total',
  compare: 'gt',
  value: fixed(1000),
  kind: 'number',
};
const CONFIRMED: ConditionLine = {
  field: 'status',
  compare: 'equals',
  value: fixed('confirmed'),
  kind: 'text',
};

describe('reading an expression', () => {
  it.each([
    ['total > 1000', all({ field: 'total', compare: 'gt', value: fixed(1000) })],
    ['1000 < total', all({ field: 'total', compare: 'gt', value: fixed(1000) })],
    ['input.total >= 2.5', all({ field: 'total', compare: 'gte', value: fixed(2.5) })],
    ['balance < -5', all({ field: 'balance', compare: 'lt', value: fixed(-5) })],
    [
      `entity.status == 'on hold'`,
      all({ field: 'status', compare: 'equals', value: fixed('on hold') }),
    ],
    [
      'customer.tier != "gold"',
      all({ field: 'customer.tier', compare: 'not_equals', value: fixed('gold') }),
    ],
    ['is_vip', all({ field: 'is_vip', compare: 'equals', value: fixed(true) })],
    ['!is_vip', all({ field: 'is_vip', compare: 'not_equals', value: fixed(true) })],
    ['note == null', all({ field: 'note', compare: 'is_empty' })],
    ['size(tags) > 0', all({ field: 'tags', compare: 'is_not_empty', kind: 'data' })],
    [
      'total > credit_limit',
      all({ field: 'total', compare: 'gt', value: { from: 'field', field: 'credit_limit' } }),
    ],
    [
      'due_date < "{{date}}"',
      all({ field: 'due_date', compare: 'lt', value: { from: 'today', days: 0 } }),
    ],
    ['{{entity.total > 5}}', all({ field: 'total', compare: 'gt', value: fixed(5) })],
    [
      'status == "a" || status == "b"',
      any(
        { field: 'status', compare: 'equals', value: fixed('a') },
        { field: 'status', compare: 'equals', value: fixed('b') },
      ),
    ],
  ])('%s', (expression, list) => {
    expect(parseCondition(expression)).toEqual(list);
  });

  it('drops the checks for a filled-in field a comparison already implies', () => {
    expect(parseCondition('total != null && total >= 1000')).toEqual(
      all({ field: 'total', compare: 'gte', value: fixed(1000) }),
    );
    expect(parseCondition('has(input.email) && input.email != null && input.email != ""')).toEqual(
      all({ field: 'email', compare: 'is_not_empty' }),
    );
    expect(parseCondition('(total != null && total > 5) || status == "a"')).toEqual(
      any(
        { field: 'total', compare: 'gt', value: fixed(5) },
        { field: 'status', compare: 'equals', value: fixed('a') },
      ),
    );
  });

  it('drops the checks for what a field is inside of', () => {
    const region = all({ field: 'custom_fields.region', compare: 'equals', value: fixed('Cairo') });
    for (const guard of ['has(custom_fields.region)', 'custom_fields != null'])
      expect(parseCondition(`${guard} && custom_fields.region == "Cairo"`)).toEqual(region);
    expect(parseCondition('has(a.b) && has(a.b.c) && a.b.c != ""')).toEqual(
      all({ field: 'a.b.c', compare: 'is_not_empty' }),
    );
    expect(parseCondition('!(tags != null && size(tags) > 0)')).toEqual(
      all({ field: 'tags', compare: 'is_empty', kind: 'data' }),
    );
  });

  it('keeps a check for a filled-in field that says something', () => {
    // An empty reason is not "other" either.
    const list = parseCondition('reason != "" && reason != "other"');
    expect(list?.lines.map((line) => line.compare)).toEqual(['is_not_empty', 'not_equals']);
    // Two empty fields are equal.
    expect(parseCondition('a != null && a == b')?.lines).toHaveLength(2);
  });

  it('reads a condition on the result of an earlier step', () => {
    const approved: ConditionList = {
      source: 'rule-1',
      match: 'all',
      lines: [{ field: 'output.approved', compare: 'equals', value: fixed(true) }],
    };
    expect(parseCondition('{{ node["rule-1"].outputs.output.approved == true }}')).toEqual(
      approved,
    );
    expect(
      readCondition({
        input: '{{node["rule-1"].outputs}}',
        cel_expression: 'output.approved == true',
      }),
    ).toEqual(approved);
    expect(
      readCondition({
        input: { answer: '{{node["rule-1"].outputs.output}}', other: '{{entity.?is_vip}}' },
        cel_expression: 'answer.approved == other',
      }),
    ).toEqual({
      ...approved,
      lines: [
        { field: 'output.approved', compare: 'equals', value: { from: 'field', field: 'is_vip' } },
      ],
    });
    expect(
      readCondition({ input: '{{node.reorder.outputs}}', cel_expression: 'output.a > output.b' }),
    ).toEqual({
      source: 'reorder',
      match: 'all',
      lines: [
        {
          field: 'output.a',
          compare: 'gt',
          value: { from: 'step', step: 'reorder', path: 'output.b' },
        },
      ],
    });
  });

  it.each([
    'total * 2 > 5',
    'total > 5 && (status == "a" || status == "b")',
    'name.startsWith("A")',
    'items.exists(i, i.qty > 3)',
    'total >',
    'total > 5 && node["x"].outputs.y == 1',
    '{{entity.total > 5}} && {{node["x"].outputs.y == 1}}',
    '!(total > 5)',
    '5 > 3',
    'total > 5 )',
    'total ~ 5',
  ])('leaves %s to the text editor', (expression) => {
    expect(parseCondition(expression)).toBeNull();
  });
});

describe('writing a condition', () => {
  const REGION: ConditionLine = {
    field: 'custom_fields.region',
    compare: 'equals',
    value: fixed('Cairo'),
    kind: 'text',
  };

  it('asks for a field that may be absent before it reads it', () => {
    const text = (line: ConditionLine) => writeCondition(all(CONFIRMED, line))['cel_expression'];
    const asked = 'status == "confirmed" && ';
    expect(text(REGION)).toBe(
      `${asked}has(custom_fields.region) && custom_fields.region == "Cairo"`,
    );
    expect(text({ ...REGION, compare: 'not_equals' })).toBe(
      `${asked}!(has(custom_fields.region) && custom_fields.region == "Cairo")`,
    );
    expect(text({ ...REGION, compare: 'is_empty' })).toBe(
      `${asked}!(has(custom_fields.region) && custom_fields.region != "")`,
    );
    // The server knows `type` only as a field of `input`, where it may be absent too.
    expect(text({ ...REGION, field: 'type' })).toBe(
      `${asked}has(input.type) && input.type == "Cairo"`,
    );
    expect(text({ field: 'tags', compare: 'is_empty', kind: 'data' })).toBe(
      `${asked}!(tags != null && size(tags) > 0)`,
    );
  });

  it('hands over values of other records as data, never as part of the expression', () => {
    const customer: ConditionLine = {
      field: 'contact',
      compare: 'equals',
      value: { from: 'step', step: 'find-1', path: 'record.name' },
      kind: 'text',
    };
    const limit: ConditionLine = {
      ...TOTAL,
      value: { from: 'step', step: 'find-1', path: 'record.credit_limit' },
    };
    const list = all(customer, limit, REGION);
    expect(writeCondition(list)).toEqual({
      cel_expression:
        'contact == other_name && total != null && other_credit_limit != null && ' +
        'total > other_credit_limit && region == "Cairo"',
      input: {
        contact: '{{entity.contact}}',
        other_name: '{{node["find-1"].outputs.record.?name}}',
        total: '{{entity.total}}',
        other_credit_limit: '{{node["find-1"].outputs.record.?credit_limit}}',
        region: '{{entity.custom_fields.?region}}',
      },
    });
    const text = all(CONFIRMED, {
      ...customer,
      value: { from: 'template', text: 'Mr {{entity.last_name}}' },
    });
    expect(writeCondition(text)).toMatchObject({
      cel_expression: 'status == "confirmed" && contact == other_value',
      input: { other_value: 'Mr {{entity.last_name}}' },
    });
    for (const written of [list, text]) {
      const lines = written.lines.map(({ kind: _kind, ...line }) => line);
      expect(readCondition(writeCondition(written))).toEqual({ ...written, lines });
    }
  });

  it('gives two fields of the same name two names', () => {
    const other: ConditionLine = {
      field: 'custom_fields.total',
      compare: 'equals',
      value: { from: 'field', field: 'total' },
      kind: 'number',
    };
    // Both empty is the same, also when neither field is on the record.
    expect(writeCondition(all(other, CONFIRMED))).toEqual({
      cel_expression: 'total == total_2 && status == "confirmed"',
      input: {
        total: '{{entity.custom_fields.?total}}',
        total_2: '{{entity.total}}',
        status: '{{entity.status}}',
      },
    });
  });

  it('stores one comparison as field, operator and value', () => {
    expect(writeCondition(all(TOTAL))).toEqual({ field: 'total', operator: 'gt', value: 1000 });
    expect(writeCondition(all({ field: 'note', compare: 'is_empty' }))).toEqual({
      field: 'note',
      operator: 'is_empty',
    });
    expect(
      writeCondition(
        all({ field: 'total', compare: 'gt', value: { from: 'field', field: 'credit_limit' } }),
      ),
    ).toEqual({ field: 'total', operator: 'gt', value: '{{entity.credit_limit}}' });
  });

  it('stores a typed amount as a number, and leaves a code of digits as text', () => {
    const typed = { ...TOTAL, value: fixed('1000.50') };
    expect(writeCondition(all(typed))).toMatchObject({ value: 1000.5 });
    const code: ConditionLine = {
      field: 'postcode',
      compare: 'equals',
      value: fixed('0123'),
      kind: 'text',
    };
    expect(writeCondition(all(typed, code))).toEqual({
      cel_expression: 'total != null && total > 1000.5 && postcode == "0123"',
    });
    // A field nobody declared keeps the text it was compared with.
    const { kind: _kind, ...unknown } = code;
    expect(writeCondition(all(typed, unknown))).toMatchObject({
      cel_expression: expect.stringContaining('postcode == "0123"') as string,
    });
  });

  it('stores several as one expression that asks for a value before comparing it', () => {
    expect(writeCondition(all(TOTAL, CONFIRMED))).toEqual({
      cel_expression: 'total != null && total > 1000 && status == "confirmed"',
    });
    expect(writeCondition(any(TOTAL, CONFIRMED))).toEqual({
      cel_expression: '(total != null && total > 1000) || status == "confirmed"',
    });
  });

  it('writes a list that reads back as the same list', () => {
    const lines: ConditionLine[] = [
      TOTAL,
      CONFIRMED,
      { field: 'note', compare: 'is_not_empty', kind: 'text' },
      { field: 'name', compare: 'contains', value: fixed('say "hi"'), kind: 'text' },
      { field: 'name', compare: 'not_contains', value: fixed('test'), kind: 'text' },
      { field: 'tags', compare: 'contains', value: fixed('vip'), kind: 'data' },
      { field: 'photos', compare: 'is_empty', kind: 'data' },
      { field: 'is_active', compare: 'equals', value: fixed(false), kind: 'yes_no' },
      { field: 'due_date', compare: 'lte', value: { from: 'today', days: 7 }, kind: 'date' },
      { field: 'type', compare: 'equals', value: fixed('b2b'), kind: 'text' },
      REGION,
      { ...REGION, compare: 'not_equals' },
      { ...REGION, compare: 'not_contains' },
      { ...REGION, value: { from: 'today', days: 0 } },
      { field: 'custom_fields.size', compare: 'is_empty', kind: 'text' },
      { field: 'custom_fields.size', compare: 'is_not_empty', kind: 'text' },
      {
        field: 'total',
        compare: 'lte',
        value: { from: 'field', field: 'custom_fields.limit' },
        kind: 'number',
      },
      {
        field: 'total',
        compare: 'lte',
        value: { from: 'field', field: 'credit_limit' },
        kind: 'number',
      },
    ];
    const elsewhere: ConditionLine[] = [
      {
        field: 'total',
        compare: 'gt',
        value: { from: 'step', step: 'find-1', path: 'record.total' },
        kind: 'number',
      },
    ];
    for (const [match, written] of [
      ['all', lines],
      ['any', lines],
      ['all', [...lines, ...elsewhere]],
      ['any', [...elsewhere, ...lines]],
    ] as const) {
      const list: ConditionList = { source: '', match, lines: written };
      const read = readCondition(writeCondition(list));
      expect(read?.match).toBe(match);
      expect(read?.lines).toEqual(
        written.map(({ kind, ...line }) => (kind === 'data' ? { ...line, kind } : line)),
      );
      expect(writeCondition(read!)).toEqual(writeCondition(list));
    }
    for (const line of [...lines, ...elsewhere]) {
      const { kind: _kind, ...plain } = line;
      expect(readCondition(writeCondition(all(line)))).toEqual(all(plain));
    }
  });

  it('keeps what a condition on a step looks at', () => {
    const list: ConditionList = {
      source: 'find-1',
      match: 'all',
      lines: [
        { field: 'record.total', compare: 'gt', value: { from: 'field', field: 'total' } },
        { field: 'record.status', compare: 'equals', value: fixed('open') },
      ],
    };
    expect(writeCondition(list)).toEqual({
      cel_expression:
        'total != null && other_total != null && total > other_total && status == "open"',
      input: {
        total: '{{node["find-1"].outputs.record.?total}}',
        other_total: '{{entity.total}}',
        status: '{{node["find-1"].outputs.record.?status}}',
      },
    });
    expect(readCondition(writeCondition(list))).toEqual(list);
    const own = { ...list, lines: [list.lines[1]!, { ...list.lines[1]!, value: fixed('late') }] };
    expect(writeCondition(own)['input']).toBe('{{node["find-1"].outputs}}');
    expect(readCondition(writeCondition(own))).toEqual(own);
  });

  it('refuses a line without a field or a value, and says which', () => {
    expect(() => writeCondition(all({ field: 'total', compare: 'gt' }))).toThrow(/“Total”/);
    expect(() => writeCondition(all({ field: '', compare: 'equals' }))).toThrow(/Choose a field/);
    expect(writeCondition(all())).toEqual({});
  });

  it('shows the finished lines as text', () => {
    expect(conditionExpression(all(CONFIRMED, { field: 'total', compare: 'gt' }))).toEqual({
      cel_expression: 'status == "confirmed"',
    });
  });

  it('names the fields a text has come to use, where every name is spelled out', () => {
    const fields: FieldChoice[] = ['total', 'status', 'note', 'type', 'custom_fields.region'].map(
      (name) => ({ name, label: name }),
    );
    const input = { total: '{{entity.total}}', other_limit: '{{node["f"].outputs.record.?limit}}' };
    expect(withUsedFields(input, 'total > other_limit * 2', fields)).toBe(input);
    expect(
      withUsedFields(
        input,
        'total > other_limit || input.type == "note" || custom_fields.region == status',
        fields,
      ),
    ).toEqual({
      ...input,
      type: '{{entity.type}}',
      custom_fields: '{{entity.custom_fields}}',
      status: '{{entity.status}}',
    });
  });
});

describe('a condition stored with an operator', () => {
  it('reads as one line', () => {
    expect(readCondition({ field: 'customer.tier', operator: 'equals', value: 'gold' })).toEqual(
      all({ field: 'customer.tier', compare: 'equals', value: fixed('gold') }),
    );
  });

  it('stays unread when it says something a line cannot', () => {
    expect(readCondition({ field: 'a', operator: 'equals', value: { b: 1 } })).toBeNull();
    expect(readCondition({ field: 'a', operator: 'like', value: 'x' })).toBeNull();
    expect(
      readCondition({ field: 'a', operator: 'equals', value: 'x', input: '{"a":1}' }),
    ).toBeNull();
  });

  it('reads nothing stored as a condition with no lines yet', () => {
    expect(readCondition({})).toEqual(all());
  });
});

describe('words', () => {
  it('says what a condition asks', () => {
    expect(conditionWords(all(TOTAL, CONFIRMED))).toBe(
      'Total is more than 1,000 and Status is Confirmed',
    );
    expect(
      conditionWords(
        any(
          { field: 'due_date', compare: 'lt', value: { from: 'today', days: 0 } },
          { field: 'customer_id', compare: 'is_empty' },
        ),
      ),
    ).toBe('Due date is before today or Customer is empty');
    expect(
      conditionWords({
        source: 'find-1',
        match: 'all',
        lines: [{ field: 'record.credit_limit', compare: 'lte', value: fixed(0) }],
      }),
    ).toBe('Credit limit is at most 0');
  });

  it('says before and after of a day, also where nobody told what the field holds', () => {
    const line = { field: 'due_date', compare: 'lt' } as const;
    expect(conditionWords(all({ ...line, value: fixed('2026-01-31') }))).toBe(
      'Due date is before 2026-01-31',
    );
    expect(conditionWords(all({ ...line, value: { from: 'today', days: 0 } }))).toBe(
      'Due date is before today',
    );
    expect(conditionWords(all({ ...line, field: 'total', value: fixed('31') }))).toBe(
      'Total is less than 31',
    );
  });

  it('knows when a line is finished', () => {
    expect(isLineComplete(TOTAL)).toBe(true);
    expect(isLineComplete({ ...TOTAL, field: ' ' })).toBe(false);
    expect(isLineComplete({ ...TOTAL, value: undefined })).toBe(false);
    expect(isLineComplete({ field: 'note', compare: 'is_empty' })).toBe(true);
  });

  it('offers the comparisons that fit what a field holds', () => {
    const of = (kind: FieldChoice['kind'], more: Partial<FieldChoice> = {}) =>
      comparisonsFor({ name: 'x', kind, ...more });
    expect(of('yes_no')).toEqual(['equals']);
    // Nobody may have answered a question of the company's own.
    expect(of('yes_no', { name: 'record.custom_fields.gift' })).toContain('is_empty');
    expect(of('datetime')).not.toContain('equals');
    expect(of('number')).toContain('gte');
    expect(of('text')).not.toContain('gt');
    expect(of('text')).toContain('contains');
    expect(of('text', { options: ['draft'] })).not.toContain('contains');
    expect(of(undefined)).toHaveLength(10);
    expect(comparisonsFor(undefined)).toHaveLength(10);
  });
});
