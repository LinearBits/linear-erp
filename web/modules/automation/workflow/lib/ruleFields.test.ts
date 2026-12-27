import { describe, expect, it } from 'vitest';
import {
  answerLabel,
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
