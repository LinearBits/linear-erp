import { describe, expect, it } from 'vitest';
import { cellText, cellValue, isExactNumber, listText, splitList } from './cells';
import {
  evaluateDecisionTableLocally,
  formulaCells,
  HIT_POLICIES,
  parseDecisionTableDoc,
  serializeDecisionTableDoc,
  unfinishedCondition,
  type ConditionOp,
  type DecisionTableDoc,
} from './model';
import { DECISION_TABLE_STARTERS } from './starters';

describe('Decision Table model & local evaluator', () => {
  it('round-trips structured visual documents through backend JSON', () => {
    const starter = DECISION_TABLE_STARTERS[0]!;
    const json = serializeDecisionTableDoc(starter.doc);
    expect(json['hit_policy']).toBe('first');
    expect(json['inputs']).toEqual(['amount', 'quantity']);
    expect(json['outputs']).toEqual(['discount_percent', 'tier_label']);

    const reparsed = parseDecisionTableDoc(json);
    expect(reparsed.hitPolicy).toBe('first');
    expect(reparsed.inputs).toEqual(['amount', 'quantity']);
    expect(reparsed.rules.length).toBe(starter.doc.rules.length);
  });

  it('evaluates first-match and collect-all hit policies accurately', () => {
    const starter = DECISION_TABLE_STARTERS[0]!;
    const bulk = evaluateDecisionTableLocally(starter.doc, { amount: 650, quantity: 5 });
    expect(bulk.matchedRowIds).toEqual(['r2']);
    expect(bulk.outputs).toEqual([{ discount_percent: 10, tier_label: 'Bulk' }]);

    const collectDoc = { ...starter.doc, hitPolicy: 'collect' as const };
    const collected = evaluateDecisionTableLocally(collectDoc, { amount: 1200, quantity: 25 });
    expect(collected.matchedRowIds).toEqual(['r1', 'r2', 'r3', 'r4']);
    expect(collected.outputs.length).toBe(4);
  });

  it('supports in-list and contains operators', () => {
    const doc = parseDecisionTableDoc({
      hit_policy: 'first',
      inputs: ['region', 'sku'],
      outputs: ['expedite'],
      rules: [
        {
          when: { region: { in: ['US', 'CA'] }, sku: { contains: 'PRO' } },
          then: { expedite: true },
        },
      ],
    });
    const hit = evaluateDecisionTableLocally(doc, { region: 'CA', sku: 'WIDGET-PRO-1' });
    expect(hit.outputs).toEqual([{ expedite: true }]);
    const miss = evaluateDecisionTableLocally(doc, { region: 'EU', sku: 'WIDGET-PRO-1' });
    expect(miss.outputs).toEqual([]);
    const tagged = evaluateDecisionTableLocally(doc, { region: 'US', sku: ['PRO', 'XL'] });
    expect(tagged.outputs).toEqual([{ expedite: true }]);
  });

  it('matches a row only when the rule engine would', () => {
    const matches = (op: ConditionOp, value: string, actual: unknown) =>
      evaluateDecisionTableLocally(
        {
          hitPolicy: 'first',
          inputs: ['x'],
          outputs: ['y'],
          rules: [{ id: 'r', when: { x: { op, value } }, then: { y: '1' } }],
        },
        actual === undefined ? {} : { x: actual },
      ).matchedRowIds.length === 1;

    expect(matches('==', 'gold', 'gold')).toBe(true);
    expect(matches('==', 'gold', 'Gold')).toBe(false);
    expect(matches('==', '15', 15)).toBe(true);
    expect(matches('==', '15', '15')).toBe(false);
    expect(matches('==', '"15"', '15')).toBe(true);
    expect(matches('==', '"15"', 15)).toBe(false);
    expect(matches('==', 'true', 'true')).toBe(false);
    expect(matches('==', '""', '')).toBe(true);
    expect(matches('==', '""', undefined)).toBe(false);
    expect(matches('==', 'null', undefined)).toBe(true);
    expect(matches('!=', 'gold', undefined)).toBe(true);
    expect(matches('!=', '5', '5')).toBe(true);
    expect(matches('>=', '100', 150)).toBe(true);
    expect(matches('>=', '100', '150')).toBe(false);
    expect(matches('>=', '100', undefined)).toBe(false);
    expect(matches('<', 'ten', 5)).toBe(false);
    expect(matches('in', 'us, "a, b", 3', 'a, b')).toBe(true);
    expect(matches('in', 'us, "a, b", 3', 3)).toBe(true);
    expect(matches('in', 'us, "a, b", 3', 'US')).toBe(false);
    expect(matches('contains', 'pro', 'WIDGET-PRO')).toBe(false);
    expect(matches('contains', 'PRO', ['PROMO'])).toBe(false);
    expect(matches('contains', 'PRO', 12)).toBe(false);
    expect(matches('>=', '', 5)).toBe(false);
    expect(matches('any', '', undefined)).toBe(true);
  });

  it('leaves a blank or null output out of the result and nests a dotted one', () => {
    const out = evaluateDecisionTableLocally(
      {
        hitPolicy: 'collect',
        inputs: ['order.total'],
        outputs: ['fee.pct', 'fee.label', 'note', 'flag'],
        rules: [
          {
            id: 'r',
            when: { 'order.total': { op: '>', value: '10' } },
            then: { 'fee.pct': '2.5', 'fee.label': '"2.5"', note: '', flag: 'null' },
          },
        ],
      },
      { order: { total: 11 } },
    );
    expect(out.outputs).toEqual([{ fee: { pct: 2.5, label: '2.5' } }]);
  });

  it('keeps what a value is through the grid JSON', () => {
    const json = {
      hit_policy: 'collect',
      inputs: ['code', 'tags'],
      outputs: ['label', 'rate'],
      rules: [
        {
          description: 'Text that looks like a number',
          when: { code: { '==': '15' }, tags: { in: ['a,b', 7, ''] } },
          then: { label: '', rate: 7 },
        },
        { when: { code: 15, tags: { contains: ' x ' } }, then: { label: 'true' } },
        { when: { code: { '!=': null } }, then: { rate: '7' } },
      ],
    };
    const doc = parseDecisionTableDoc(json);
    expect(doc.rules.map((rule) => [rule.when, rule.then])).toEqual([
      [
        { code: { op: '==', value: '"15"' }, tags: { op: 'in', value: '"a,b", 7, ""' } },
        { label: '""', rate: '7' },
      ],
      [
        { code: { op: '==', value: '15' }, tags: { op: 'contains', value: '" x "' } },
        { label: '"true"', rate: '' },
      ],
      [
        { code: { op: '!=', value: 'null' }, tags: { op: 'any', value: '' } },
        { label: '', rate: '"7"' },
      ],
    ]);
    expect(serializeDecisionTableDoc(doc)).toEqual({
      ...json,
      rules: [
        { ...json.rules[0], when: { code: '15', tags: { in: ['a,b', 7, ''] } } },
        json.rules[1],
        json.rules[2],
      ],
    });
    expect(parseDecisionTableDoc(serializeDecisionTableDoc(doc))).toEqual(doc);
    expect(parseDecisionTableDoc({ hit_policy: 'unique' }).hitPolicy).toBe('first');
    expect(HIT_POLICIES.map((policy) => policy.value)).toEqual(['first', 'collect']);
  });
});

describe('formula cells and unfinished conditions', () => {
  const doc: DecisionTableDoc = {
    hitPolicy: 'first',
    inputs: ['amount', 'tier'],
    outputs: ['fee', 'label'],
    rules: [
      {
        id: 'row_1',
        when: { amount: { op: 'expr', value: '> credit_limit' }, tier: { op: 'any', value: '' } },
        then: { fee: '= amount * 0.02', label: '"=SUM"' },
      },
      {
        id: 'row_2',
        when: { amount: { op: '>=', value: '10' }, tier: { op: '==', value: 'gold' } },
        then: { fee: '5', label: '' },
      },
    ],
  };

  it('keeps a formula through the grid JSON as { expr } and text that starts with = as text', () => {
    const json = serializeDecisionTableDoc(doc);
    expect(json['rules']).toEqual([
      {
        when: { amount: { expr: '> credit_limit' } },
        then: { fee: { expr: ' amount * 0.02' }, label: '=SUM' },
      },
      { when: { amount: { '>=': 10 }, tier: 'gold' }, then: { fee: 5 } },
    ]);
    expect(parseDecisionTableDoc(json)).toEqual({
      ...doc,
      rules: [{ ...doc.rules[0], then: { fee: '= amount * 0.02', label: '"=SUM"' } }, doc.rules[1]],
    });
    expect(cellText('=SUM')).toBe('"=SUM"');
    expect(cellValue('"=SUM"')).toBe('=SUM');
  });

  it('has no dry run for a formula: it counts the cells and matches nothing on one', () => {
    expect(formulaCells(doc)).toBe(2);
    expect(formulaCells(DECISION_TABLE_STARTERS[0]!.doc)).toBe(0);
    const out = evaluateDecisionTableLocally(doc, { amount: 50, tier: 'gold', credit_limit: 1 });
    expect(out.matchedRowIds).toEqual(['row_2']);
    const formulaOutput: DecisionTableDoc = {
      ...doc,
      rules: [{ ...doc.rules[1]!, then: { fee: '= amount * 2', label: 'x' } }],
    };
    expect(
      evaluateDecisionTableLocally(formulaOutput, { amount: 50, tier: 'gold' }).outputs,
    ).toEqual([{ label: 'x' }]);
  });

  it('names the first condition that has an operator and no value', () => {
    expect(unfinishedCondition(doc)).toBeNull();
    const blank = (op: ConditionOp): DecisionTableDoc => ({
      ...doc,
      rules: [
        doc.rules[0]!,
        { ...doc.rules[1]!, when: { ...doc.rules[1]!.when, tier: { op, value: ' ' } } },
      ],
    });
    for (const op of ['==', '>=', 'contains', 'in', 'expr'] as const) {
      expect(unfinishedCondition(blank(op)), op).toBe('Row 2, tier');
      // Left as it is, the grid JSON would read the cell back as Any.
      expect(
        parseDecisionTableDoc(serializeDecisionTableDoc(blank(op))).rules[1]?.when['tier'],
      ).toEqual({ op: 'any', value: '' });
    }
    expect(unfinishedCondition(blank('any'))).toBeNull();
  });

  it('counts a number’s digits without the zeros in front', () => {
    for (const number of [
      '0',
      '-0.5',
      '123456789012345',
      '000123456789012345',
      '12345.6789012345',
    ]) {
      expect(isExactNumber(number), number).toBe(true);
    }
    for (const number of ['1234567890123456', '-1234567890123456', '0.1234567890123456']) {
      expect(isExactNumber(number), number).toBe(false);
    }
  });
});

describe('the text of a value cell', () => {
  it('reads a number, true, false and null as such and anything else as text', () => {
    expect(cellValue(' 15 ')).toBe(15);
    expect(cellValue('-2.50')).toBe(-2.5);
    expect(cellValue('true')).toBe(true);
    expect(cellValue('null')).toBeNull();
    expect(cellValue('gold')).toBe('gold');
    expect(cellValue('"15"')).toBe('15');
    expect(cellValue('""')).toBe('');
    expect(cellValue('"')).toBe('"');
    expect(cellValue('1e3')).toBe('1e3');
  });

  it('writes a value as the text that reads back as it', () => {
    for (const value of [
      'gold',
      '15',
      '',
      ' a ',
      'true',
      'null',
      '"x"',
      '"',
      'a"',
      15,
      false,
      null,
    ]) {
      expect(cellValue(cellText(value)), JSON.stringify(value)).toBe(value);
    }
    expect(cellText('gold')).toBe('gold');
    expect(cellText('15')).toBe('"15"');
    expect(cellText('')).toBe('""');
    expect(cellText({ a: 1 })).toBe('{"a":1}');
  });

  it('splits a list at the commas outside quotes', () => {
    expect(splitList('us, ca ,, "a, b", "", 3')).toEqual(['us', 'ca', '"a, b"', '""', '3']);
    expect(splitList(' , ')).toEqual([]);
    expect(splitList('"a" b, c')).toEqual(['"a" b', 'c']);
    expect(listText(['a,b', 7, '', 'us'])).toBe('"a,b", 7, "", us');
  });
});
