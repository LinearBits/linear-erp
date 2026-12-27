import { describe, expect, it } from 'vitest';
import {
  answerLabel,
  answerMeaning,
  isChosenInput,
  kindWords,
  parseRuleGuide,
  readLabel,
  schemaRuleFields,
  schemaVocabulary,
} from './ruleFields';

const guide = parseRuleGuide({
  reads: [
    {
      name: '',
      label: 'Sales order',
      record: 'SalesOrder',
      fields: [
        { name: 'total', label: 'Total', kind: 'number' },
        { name: 'status', label: 'Status', kind: 'text', options: ['draft', 'on_hold'] },
        { name: 'customer_id', label: 'Customer', kind: 'record', record: 'Customer' },
      ],
    },
    {
      name: '',
      label: 'The change',
      fields: [{ name: 'changed_fields', label: 'Fields that change', kind: 'data' }],
    },
    {
      name: 'before',
      label: 'Before the change',
      fields: [{ name: 'total', label: 'Total', kind: 'number' }],
    },
    {
      name: 'customer',
      label: 'Customer',
      fields: [{ name: 'tier', label: 'Tier', kind: 'text' }],
    },
    { name: 'request', label: 'What was asked', fields: [] },
    {
      name: 'user',
      label: 'Who makes the change',
      fields: [
        { name: 'role', label: 'Role', kind: 'text' },
        { name: 'roles', label: 'All roles', kind: 'data' },
      ],
    },
  ],
  answers: [
    { name: 'allowed', label: 'Allow it', kind: 'yes_no' },
    { name: 'message', label: 'Message when it is refused', kind: 'text' },
    { name: 'require_role', label: 'Only with the role', kind: 'text' },
    { name: 'set.priority', label: 'Priority', kind: 'text', options: ['low', 'high'] },
  ],
});

describe('the names of a rule on a record', () => {
  it('puts the group in front of the names of a connected record, not of the record’s own', () => {
    expect(guide.readByPath.get('total')?.kind).toBe('number');
    expect(guide.readByPath.get('customer.tier')?.label).toBe('Tier');
    expect(readLabel(guide, 'total')).toBe('Total');
    expect(readLabel(guide, 'customer.tier')).toBe('Customer: Tier');
    expect(readLabel(guide, 'before.total')).toBe('Before the change: Total');
  });

  it('knows roles, choices, and the record’s fields behind "fields that change"', () => {
    expect(guide.readByPath.get('user.role')?.kind).toBe('role');
    expect(guide.readByPath.get('user.roles')?.kind).toBe('roles');
    expect(guide.answerByPath.get('require_role')?.kind).toBe('roles');
    expect(guide.readByPath.get('status')?.options).toEqual([
      { value: 'draft', label: 'Draft' },
      { value: 'on_hold', label: 'On hold' },
    ]);
    const changed = guide.readByPath.get('changed_fields');
    expect(changed?.kind).toBe('list');
    expect(changed?.options?.[0]).toEqual({ value: 'total', label: 'Total' });
  });

  it('is about the record itself, and about none when an action names none', () => {
    expect(guide.about).toBe('SalesOrder');
    const asked = {
      name: 'request',
      label: 'What was asked',
      record: 'SalesOrder',
      fields: [{ name: 'customer_id', label: 'Customer', kind: 'record', record: 'Customer' }],
    };
    expect(parseRuleGuide({ reads: [asked], answers: [] }).about).toBe('');
    // Whoever may not open the record is not told its fields.
    const customer = { name: 'customer', label: 'Customer', record: 'Customer', fields: [] };
    expect(parseRuleGuide({ reads: [customer], answers: [] }).about).toBe('');
  });

  it('knows where the record keeps its status', () => {
    expect(guide.statusField).toBe('');
    expect(parseRuleGuide({ reads: [], statusField: 'employment_status' }).statusField).toBe(
      'employment_status',
    );
  });

  it('leaves out a group with nothing in it', () => {
    expect(guide.reads.map((g) => g.name)).toEqual(['', '', 'before', 'customer', 'user']);
  });

  it('names the answers in plain words', () => {
    expect(answerLabel(guide, 'allowed')).toBe('Decision');
    expect(answerLabel(guide, 'message')).toBe('Message when refused');
    expect(answerLabel(guide, 'require_role')).toBe('Ask for a role');
    expect(answerLabel(guide, 'set.priority')).toBe('Fill in Priority');
    expect(answerLabel(guide, 'set.due_date')).toBe('Fill in Due date');
  });

  it('says what happens with each answer', () => {
    expect(answerMeaning(guide, 'allowed')).toBe(
      '“No” refuses: it is not done. “Yes” lets it go on.',
    );
    expect(answerMeaning(guide, 'set.priority')).toBe(
      'The field gets this value, in place of what was typed.',
    );
    expect(answerMeaning(guide, 'something_else')).toBe('');
  });

  it('says what a field holds', () => {
    expect(kindWords(guide.readByPath.get('customer_id')!)).toBe('Customer');
    expect(kindWords(guide.readByPath.get('status')!)).toBe('Choice');
    expect(kindWords(guide.readByPath.get('total')!)).toBe('Number');
  });
});

describe('the names of a rule that comes with the ERP', () => {
  const inputs = schemaRuleFields({
    properties: {
      entity_type: {
        type: 'string',
        description: 'What is approved',
        examples: ['purchase_order'],
      },
      amount: { type: 'number' },
      requester_role: { type: 'string' },
      customer_id: { type: 'string' },
      channel: { type: 'string', enum: ['pos', 'web'] },
      items: { type: 'array' },
      due: { type: 'string', format: 'date' },
    },
  });

  it('reads kinds, choices, examples and descriptions from the schema', () => {
    expect(inputs.map((f) => [f.path, f.kind])).toEqual([
      ['entity_type', 'text'],
      ['amount', 'number'],
      ['requester_role', 'role'],
      ['customer_id', 'record'],
      ['channel', 'text'],
      ['items', 'data'],
      ['due', 'date'],
    ]);
    expect(inputs[0]).toMatchObject({
      label: 'Entity type',
      description: 'What is approved',
      examples: ['purchase_order'],
    });
    expect(inputs[3]).toMatchObject({ label: 'Customer', record: 'Customer' });
    expect(inputs[4]?.options?.map((o) => o.label)).toEqual(['Pos', 'Web']);
  });

  it('offers the fields inside a document by their whole names, in a group of their own', () => {
    const [method, amounts] = schemaRuleFields({
      properties: {
        payment_method: { type: 'string', title: 'Payment method' },
        payment_amounts: {
          type: 'object',
          title: 'Paid by method',
          properties: { cash: { type: 'number', title: 'Cash', description: 'Paid in cash' } },
        },
      },
    });
    const words = schemaVocabulary([method!, amounts!], [], false);
    expect(words.reads.map((group) => [group.label, group.fields.map((f) => f.path)])).toEqual([
      ['What the rule is told', ['payment_method']],
      ['Paid by method', ['payment_amounts.cash']],
    ]);
    expect(words.readByPath.get('payment_amounts.cash')).toMatchObject({
      kind: 'number',
      description: 'Paid in cash',
    });
    expect(readLabel(words, 'payment_amounts.cash')).toBe('Paid by method: Cash');
  });

  it('tells the inputs that are chosen from a list from the ones somebody types', () => {
    expect(['customer_id', 'cashier_id', 'approver_role'].map(isChosenInput)).toEqual([
      true,
      true,
      true,
    ]);
    expect(['points_balance', 'category', 'rule_id'].map(isChosenInput)).toEqual([
      false,
      false,
      false,
    ]);
  });

  it('says what an answer does in the words of the form, where Yes and No stand', () => {
    const outputs = schemaRuleFields({
      properties: {
        eligible: { type: 'boolean', description: 'False refuses the return. Blank takes it.' },
        note: { type: 'string', description: 'False is a text here' },
      },
    });
    const words = schemaVocabulary([], outputs, false);
    expect(answerMeaning(words, 'eligible')).toBe('“No” refuses the return. Empty takes it.');
    expect(answerMeaning(words, 'note')).toBe('False is a text here');
    expect(answerMeaning(words, 'unknown')).toBe('');
  });

  it('keeps an answer’s own name', () => {
    const words = schemaVocabulary(
      inputs,
      schemaRuleFields({ properties: { allowed: { type: 'boolean' } } }),
      false,
    );
    expect(answerLabel(words, 'allowed')).toBe('Allowed');
    expect(readLabel(words, 'not_listed.here')).toBe('Not listed here');
  });
});
