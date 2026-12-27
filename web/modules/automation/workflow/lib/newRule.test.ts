import { describe, expect, it } from 'vitest';
import {
  firstTable,
  freeTableSlug,
  isTableSlug,
  newRuleState,
  placeWhen,
  readNewRule,
  ruleSubjects,
  startTable,
  subjectOf,
} from './newRule';
import { vocabulary, type RuleField } from './ruleFields';

const field = (path: string, kind: RuleField['kind'], options?: string[]): RuleField => ({
  path,
  label: path,
  kind,
  ...(options ? { options: options.map((value) => ({ value, label: value })) } : {}),
});
const words = (...fields: RuleField[]) =>
  vocabulary([{ name: '', label: 'Sales order', fields }], [field('allowed', 'yes_no')], {
    hook: true,
  });

const places = {
  records: [
    {
      type: 'SalesOrder',
      title: 'Sales order',
      module: 'sales',
      moments: [
        { key: 'record.salesorder.create', when: 'When a sales order is created' },
        { key: 'record.salesorder.status', when: 'When a sales order changes status' },
      ],
    },
  ],
  actions: [
    {
      key: 'action.sellMembership',
      title: 'Sell membership',
      when: 'Before “Sell membership”',
      module: 'memberships',
      record: 'Membership',
    },
    {
      key: 'action.convertQuotation',
      title: 'Convert quotation',
      when: 'Before a quotation is converted',
      module: 'sales',
      record: 'Quotation',
    },
  ],
};

describe('the first row of a new rule', () => {
  it('starts with how much it is about, and refuses', () => {
    const doc = firstTable(
      words(field('number', 'text'), field('discount', 'number'), field('total', 'number')),
    );
    expect(doc.inputs).toEqual(['total']);
    expect(doc.outputs).toEqual(['allowed', 'message']);
    expect(doc.rules[0]).toMatchObject({
      when: { total: { op: '>', value: '' } },
      then: { allowed: 'false', message: '' },
    });
  });

  it('starts with the new status where the status changes', () => {
    const doc = firstTable(
      words(field('total', 'number'), field('new_status', 'text', ['draft', 'sent'])),
    );
    expect(doc.rules[0]?.when).toEqual({ new_status: { op: '==', value: '' } });
  });

  it('has something to ask when the record has neither', () => {
    expect(firstTable(words(field('note', 'text'))).inputs).toEqual(['note']);
    expect(firstTable(words()).inputs).toEqual(['category']);
  });

  it('takes a ready-made table by its id', () => {
    expect(startTable(words(), 'volume-discount').rules.length).toBeGreaterThan(1);
    expect(startTable(words(), 'gone').rules).toHaveLength(1);
  });
});

describe('what was chosen before the editor opens', () => {
  it('comes back as it was sent, and anything else is nothing', () => {
    const rule = { name: 'Large orders', shape: 'tree' as const };
    expect(readNewRule(newRuleState(rule))).toEqual(rule);
    expect(readNewRule(null)).toBeNull();
    expect(readNewRule({ from: '/erp' })).toBeNull();
  });
});

describe('the places a rule can stand', () => {
  it('lists records with their moments and actions by their name', () => {
    const subjects = ruleSubjects(places);
    expect(subjects.map((subject) => subject.title)).toEqual([
      'Sales order',
      'Sell membership',
      'Convert quotation',
    ]);
    expect(subjectOf(subjects, 'record.salesorder.status')?.title).toBe('Sales order');
    expect(subjectOf(subjects, 'record.customer.create')).toBeUndefined();
  });

  it('finds the record of a link that names no moment', () => {
    const subjects = ruleSubjects(places);
    expect(subjectOf(subjects, 'record.salesorder')?.title).toBe('Sales order');
    expect(subjectOf(subjects, 'record.sales')).toBeUndefined();
  });

  it('says when a rule is asked', () => {
    expect(placeWhen(places, 'action.sellMembership')).toBe('Before “Sell membership”');
    expect(placeWhen(places, 'record.customer.create')).toBe('');
    expect(placeWhen(undefined, 'action.sellMembership')).toBe('');
  });
});

describe('the key of a table of the company’s own', () => {
  it('is made from its name, and is one nobody has', () => {
    expect(freeTableSlug('Carrier by weight', new Set())).toBe('carrier_by_weight');
    expect(freeTableSlug('Carrier', new Set(['custom.carrier', 'custom.carrier_2']))).toBe(
      'carrier_3',
    );
  });

  it('can always be stored, whatever the name is written in', () => {
    for (const name of ['', '...', 'قواعد الشحن', 'A'.repeat(200), 'Größe & Gewicht!']) {
      expect(isTableSlug(freeTableSlug(name, new Set()))).toBe(true);
    }
  });

  it('refuses what the server would', () => {
    expect(['ok-1', 'a.b', 'a'].map(isTableSlug)).toEqual([true, true, true]);
    expect(['', 'Big', 'a..b', '-a', 'a_', 'a b'].map(isTableSlug)).toEqual(
      Array.from({ length: 6 }, () => false),
    );
  });
});
