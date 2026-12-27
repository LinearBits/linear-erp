import { describe, expect, it } from 'vitest';
import { conditionProblem, gridToJdm, jdmToGrid, outputProblem } from './jdm';
import {
  evaluateDecisionTableLocally,
  formulaCells,
  type DecisionCellCondition,
  type DecisionTableDoc,
} from './model';
import { DECISION_TABLE_STARTERS } from './starters';

const any: DecisionCellCondition = { op: 'any', value: '' };

/**
 * The grid and the document it is stored as. The backend's
 * `grid_contract_test.go` holds the same document and proves the rule engine
 * loads it and answers the scenarios below the same way.
 */
const RETURNS: DecisionTableDoc = {
  hitPolicy: 'first',
  inputs: ['sale_age_days', 'condition', 'customer.tier'],
  outputs: ['allowed', 'fee.pct', 'note'],
  rules: [
    {
      id: 'r1',
      description: 'Outside the window',
      when: { sale_age_days: { op: '>', value: '30' }, condition: any, 'customer.tier': any },
      then: { allowed: 'false', 'fee.pct': '', note: 'Too late' },
    },
    {
      id: 'r2',
      description: 'Opened box',
      when: {
        sale_age_days: { op: '<=', value: '30' },
        condition: { op: 'in', value: 'opened, "used, worn"' },
        'customer.tier': { op: '!=', value: 'gold' },
      },
      then: { allowed: 'true', 'fee.pct': '10', note: 'say "hi"' },
    },
    {
      id: 'r3',
      description: undefined,
      when: {
        sale_age_days: any,
        condition: { op: 'contains', value: 'PRO' },
        'customer.tier': { op: '==', value: '"15"' },
      },
      then: { allowed: 'true', 'fee.pct': '0', note: '""' },
    },
    {
      id: 'r4',
      description: undefined,
      when: { sale_age_days: any, condition: any, 'customer.tier': any },
      then: { allowed: 'true', 'fee.pct': '2.5', note: "it's fine" },
    },
  ],
};

const column = (id: string, field: string) => ({ id, name: field, field, type: 'expression' });

const RETURNS_JDM = {
  nodes: [
    { id: 'request', type: 'inputNode', name: 'Request', position: { x: 120, y: 48 } },
    {
      id: 'table',
      type: 'decisionTableNode',
      name: 'Return policy',
      position: { x: 120, y: 228 },
      content: {
        hitPolicy: 'first',
        inputs: [
          column('in_1', 'sale_age_days'),
          column('in_2', 'condition'),
          column('in_3', 'customer.tier'),
        ],
        outputs: [column('out_1', 'allowed'), column('out_2', 'fee.pct'), column('out_3', 'note')],
        rules: [
          {
            _id: 'r1',
            _description: 'Outside the window',
            in_1: '> 30',
            in_2: '',
            in_3: '',
            out_1: 'false',
            out_2: '',
            out_3: '"Too late"',
          },
          {
            _id: 'r2',
            _description: 'Opened box',
            in_1: '<= 30',
            in_2: 'in ["opened", "used, worn"]',
            in_3: '!= "gold"',
            out_1: 'true',
            out_2: '10',
            out_3: `'say "hi"'`,
          },
          {
            _id: 'r3',
            in_1: '',
            in_2: 'contains($, "PRO")',
            in_3: '== "15"',
            out_1: 'true',
            out_2: '0',
            out_3: '""',
          },
          {
            _id: 'r4',
            in_1: '',
            in_2: '',
            in_3: '',
            out_1: 'true',
            out_2: '2.5',
            out_3: `"it's fine"`,
          },
        ],
      },
    },
    { id: 'response', type: 'outputNode', name: 'Response', position: { x: 120, y: 408 } },
  ],
  edges: [
    { id: 'request-table', sourceId: 'request', targetId: 'table', type: 'edge' },
    { id: 'table-response', sourceId: 'table', targetId: 'response', type: 'edge' },
  ],
};

/** A stored document of one table with these columns and rules. */
function stored(
  rules: readonly Record<string, unknown>[],
  content: Record<string, unknown> = {},
): Record<string, unknown> {
  return {
    nodes: [
      { id: 'a', type: 'inputNode', name: 'Context', position: { x: 0, y: 0 } },
      {
        id: 'b',
        type: 'decisionTableNode',
        name: 'Policy',
        position: { x: 0, y: 0 },
        content: {
          hitPolicy: 'first',
          inputs: [{ id: 'inpAmount', name: 'Amount', field: 'amount', type: 'expression' }],
          outputs: [{ id: 'outFee', name: 'Fee', field: 'fee', type: 'expression' }],
          rules,
          ...content,
        },
      },
      { id: 'c', type: 'outputNode', name: 'Response', position: { x: 0, y: 0 } },
    ],
    edges: [
      { id: 'e1', sourceId: 'a', targetId: 'b', type: 'edge' },
      { id: 'e2', sourceId: 'b', targetId: 'c', type: 'edge' },
    ],
  };
}

const cellOf = (source: string) =>
  jdmToGrid(stored([{ _id: 'x', inpAmount: source, outFee: '1' }])).doc?.rules[0]?.when['amount'];
const outputOf = (source: string) =>
  jdmToGrid(stored([{ _id: 'x', inpAmount: '', outFee: source }])).doc?.rules[0]?.then['fee'];

function oneRule(when: DecisionCellCondition, then = '1'): DecisionTableDoc {
  return {
    hitPolicy: 'first',
    inputs: ['amount'],
    outputs: ['fee'],
    rules: [{ id: 'x', when: { amount: when }, then: { fee: then } }],
  };
}
const sourceOf = (when: DecisionCellCondition) =>
  (gridToJdm(oneRule(when)).nodes[1]?.['content'] as { rules: Record<string, string>[] })
    .rules[0]?.['in_1'];

const sourceOfOutput = (then: string) =>
  (gridToJdm(oneRule(any, then)).nodes[1]?.['content'] as { rules: Record<string, string>[] })
    .rules[0]?.['out_1'];

describe('the grid as the document the backend stores', () => {
  it('writes one decision table between a request and a response', () => {
    expect(gridToJdm(RETURNS, ' Return policy ')).toEqual(RETURNS_JDM);
  });

  it('reads what it wrote back as the same grid', () => {
    expect(jdmToGrid(RETURNS_JDM)).toEqual({ doc: RETURNS });
    for (const starter of DECISION_TABLE_STARTERS) {
      expect(jdmToGrid(gridToJdm(starter.doc, starter.name))).toEqual({ doc: starter.doc });
    }
  });

  it('answers a scenario the way the rule engine answers the stored document', () => {
    const run = (input: Record<string, unknown>) =>
      evaluateDecisionTableLocally(RETURNS, input).outputs[0];
    expect(run({ sale_age_days: 45, condition: 'opened', customer: { tier: 'gold' } })).toEqual({
      allowed: false,
      note: 'Too late',
    });
    const opened = { allowed: true, fee: { pct: 10 }, note: 'say "hi"' };
    expect(
      run({ sale_age_days: 10, condition: 'used, worn', customer: { tier: 'silver' } }),
    ).toEqual(opened);
    expect(run({ sale_age_days: 10, condition: 'opened' })).toEqual(opened);
    expect(run({ sale_age_days: 10, condition: 'PRO-1', customer: { tier: '15' } })).toEqual({
      allowed: true,
      fee: { pct: 0 },
      note: '',
    });
    const fallback = { allowed: true, fee: { pct: 2.5 }, note: "it's fine" };
    expect(run({ sale_age_days: 10, condition: 'PRO-1', customer: { tier: 15 } })).toEqual(
      fallback,
    );
    expect(run({ sale_age_days: '45', condition: 'new' })).toEqual(fallback);
    expect(run({ sale_age_days: 10, condition: 'Opened', customer: { tier: 'silver' } })).toEqual(
      fallback,
    );
  });

  it('quotes text with a quote mark the text does not hold', () => {
    const eq = (value: string) => sourceOf({ op: '==', value });
    expect(eq('gold')).toBe('== "gold"');
    expect(eq("it's")).toBe(`== "it's"`);
    expect(eq('say "hi"')).toBe(`== 'say "hi"'`);
    expect(eq(`it's "ok"`)).toBe('== `it\'s "ok"`');
    expect(eq('a\\b')).toBe('== "a\\b"');
    expect(eq('15')).toBe('== 15');
    expect(eq('"15"')).toBe('== "15"');
    expect(eq(' true ')).toBe('== true');
    expect(eq('null')).toBe('== null');
    expect(eq('""')).toBe('== ""');
    expect(eq('1e3')).toBe('== "1e3"');
    expect(sourceOf({ op: 'in', value: '1, two, "3", true' })).toBe('in [1, "two", "3", true]');
    expect(sourceOf({ op: 'contains', value: '15' })).toBe('contains($, "15")');
    expect(sourceOf({ op: 'contains', value: '" a "' })).toBe('contains($, " a ")');
    expect(() => eq('`${"a"}\'')).toThrow('Row 1, amount: text holding every kind of quote mark');
  });

  it('refuses a cell or a column the rule engine would not read as the grid shows it', () => {
    const save = (when: DecisionCellCondition) => () => gridToJdm(oneRule(when));
    expect(save({ op: '>=', value: '' })).toThrow(
      'Row 1, amount: add a value to compare with, or set the condition to Any.',
    );
    expect(save({ op: '==', value: '  ' })).toThrow('Row 1, amount: add a value');
    expect(save({ op: 'contains', value: '' })).toThrow('Row 1, amount: add a value');
    expect(save({ op: 'in', value: ' , ' })).toThrow('Row 1, amount: list the values to match');
    expect(save({ op: '>=', value: 'lots' })).toThrow(
      'Row 1, amount: ≥ compares numbers, and lots is not one.',
    );
    expect(save({ op: '<', value: '"5"' })).toThrow('< compares numbers');

    const columns =
      (inputs: string[], outputs = ['fee']) =>
      () =>
        gridToJdm({ hitPolicy: 'first', inputs, outputs, rules: [] });
    expect(columns(['a-b'])).toThrow('Column "a-b" is not a field name.');
    expect(columns(['1st'])).toThrow('Column "1st" is not a field name.');
    expect(columns(['order.in'])).toThrow('Column "order.in" uses "in", a word of the rule engine');
    expect(columns(['amount'], ['fee', 'fee'])).toThrow('Column "fee" is there twice.');
    expect(columns(['amount', 'order.total'], ['fee', 'amount'])).not.toThrow();
  });

  it('refuses a number of more digits than the rule engine and the preview both keep', () => {
    const long = '12345678901234567890';
    const problem = `${long} has more than 15 digits, more than a number keeps exactly. Shorten it, or put it in double quotes if it is text, like an ID.`;
    for (const when of [
      { op: '==', value: long },
      { op: '>=', value: ` ${long} ` },
      { op: '!=', value: `-${long}` },
      { op: 'in', value: `1, ${long}` },
      { op: '<', value: '0.1234567890123456' },
      { op: '==', value: '1234567890123456' },
    ] satisfies DecisionCellCondition[]) {
      expect(conditionProblem(when), when.value).toContain('has more than 15 digits');
      expect(() => gridToJdm(oneRule(when)), when.value).toThrow(
        /^Row 1, amount: .* has more than 15 digits/,
      );
    }
    expect(conditionProblem({ op: '==', value: long })).toBe(problem);
    expect(outputProblem(long)).toBe(problem);
    expect(() => gridToJdm(oneRule(any, long))).toThrow(`Row 1, fee: ${problem}`);

    // Fifteen digits are kept, zeros in front do not count, and quoted digits are text.
    for (const value of [
      '123456789012345',
      '-0000123456789012345',
      '1234567.89012345',
      '0.5',
      '0',
    ]) {
      expect(conditionProblem({ op: '>=', value }), value).toBeNull();
      expect(outputProblem(value), value).toBeNull();
    }
    expect(sourceOf({ op: '==', value: `"${long}"` })).toBe(`== "${long}"`);
    expect(sourceOf({ op: 'contains', value: long })).toBe(`contains($, "${long}")`);
    expect(conditionProblem(any)).toBeNull();
    expect(outputProblem('')).toBeNull();

    // A stored number that long opens in its cell, where it is flagged.
    expect(cellOf(`== ${long}`)).toEqual({ op: '==', value: long });
  });

  it('numbers the rows when they have no ids of their own', () => {
    const doc: DecisionTableDoc = {
      ...oneRule(any),
      rules: [
        { id: 'x', when: { amount: any }, then: { fee: '1' } },
        { id: 'x', when: { amount: any }, then: { fee: '2' } },
      ],
    };
    const content = gridToJdm(doc).nodes[1]?.['content'] as { rules: Record<string, string>[] };
    expect(content.rules.map((rule) => rule['_id'])).toEqual(['rule_1', 'rule_2']);
    expect(jdmToGrid(gridToJdm(doc)).doc?.rules.map((rule) => rule.id)).toEqual([
      'rule_1',
      'rule_2',
    ]);
  });
});

describe('a stored document as the grid', () => {
  it('reads a table written elsewhere, whatever its ids, names and quoting', () => {
    const table = stored(
      [
        { _id: 'big', _description: 'Large', inpAmount: '>=1000', outFee: "'none'" },
        { _id: 'big', inpAmount: 'in [ 5, "a,b" ,\'c\' ]', outFee: '0.50' },
        { inpAmount: '"a", "b"', outFee: 'null' },
        { inpAmount: 'true' },
        { inpAmount: null, outFee: '`plain`' },
      ],
      { passThrough: false, inputField: null, outputPath: null, executionMode: 'single' },
    );
    const read = jdmToGrid(table);
    expect(read).toEqual({
      doc: {
        hitPolicy: 'first',
        inputs: ['amount'],
        outputs: ['fee'],
        rules: [
          {
            id: 'row_1',
            description: 'Large',
            when: { amount: { op: '>=', value: '1000' } },
            then: { fee: 'none' },
          },
          {
            id: 'row_2',
            description: undefined,
            when: { amount: { op: 'in', value: '5, "a,b", c' } },
            then: { fee: '0.50' },
          },
          {
            id: 'row_3',
            description: undefined,
            when: { amount: { op: 'in', value: 'a, b' } },
            then: { fee: 'null' },
          },
          {
            id: 'row_4',
            description: undefined,
            when: { amount: { op: '==', value: 'true' } },
            then: { fee: '' },
          },
          { id: 'row_5', description: undefined, when: { amount: any }, then: { fee: 'plain' } },
        ],
      },
    });
    const rewritten = gridToJdm(read.doc!, 'Policy');
    const content = rewritten.nodes[1]?.['content'] as { rules: Record<string, string>[] };
    expect(content.rules).toEqual([
      { _id: 'row_1', _description: 'Large', in_1: '>= 1000', out_1: '"none"' },
      { _id: 'row_2', in_1: 'in [5, "a,b", "c"]', out_1: '0.50' },
      { _id: 'row_3', in_1: 'in ["a", "b"]', out_1: 'null' },
      { _id: 'row_4', in_1: '== true', out_1: '' },
      { _id: 'row_5', in_1: '', out_1: '"plain"' },
    ]);
    expect(jdmToGrid(rewritten)).toEqual(read);
  });

  it('shows each literal as cell text that is stored as the same literal', () => {
    for (const source of [
      '== "gold"',
      '!= "15"',
      '== ""',
      '== " padded "',
      '== "true"',
      `== 'say "hi"'`,
      '== `it\'s "ok"`',
      '== "\\"',
      '== "a, b"',
      '== -2.50',
      '== null',
      '!= false',
      '< 0',
      'in ["", "x y", 3, null]',
      `in ['say "hi"', "it's"]`,
      'contains($, "")',
      'contains($, "15")',
      `contains($, 'a "b"')`,
    ]) {
      const cell = cellOf(source);
      expect(cell, source).toBeDefined();
      expect(sourceOf(cell!), source).toBe(source);
    }
    for (const source of ['"gold"', '"15"', '""', '-2.50', 'true', 'null', `'say "hi"'`, '" x "']) {
      const text = outputOf(source);
      expect(text, source).toBeDefined();
      const back = gridToJdm(oneRule(any, text)).nodes[1]?.['content'] as {
        rules: Record<string, string>[];
      };
      expect(back.rules[0]?.['out_1'], source).toBe(source);
    }
    expect(cellOf('== "gold"')).toEqual({ op: '==', value: 'gold' });
    expect(cellOf('== "15"')).toEqual({ op: '==', value: '"15"' });
    expect(cellOf('== ""')).toEqual({ op: '==', value: '""' });
    expect(cellOf('contains($, "15")')).toEqual({ op: 'contains', value: '15' });
    expect(outputOf('"it\'s"')).toBe("it's");
  });

  it('opens a cell that is not a condition or a literal as a formula, stored back unchanged', () => {
    const conditions = [
      '> void_pin_above_cashier',
      '> "5"',
      'in []',
      'in [1, limit]',
      'in [1, 2,]',
      'not in ["a"]',
      '[1..5]',
      '>= 1 and <= 5',
      '== "a" or == "b"',
      '== `a${b}`',
      'contains($, 15)',
      'startsWith($, "a")',
      'null',
      '1e3',
      '  $ > 10 and $ < 20 ',
    ];
    const outputs = ['base_price * 0.85', '[1, 2]', ' amount > 100 ? "high" : "low"', '= odd'];
    for (const source of conditions) {
      expect(cellOf(source), source).toEqual({ op: 'expr', value: source });
      expect(sourceOf({ op: 'expr', value: source }), source).toBe(source);
    }
    for (const source of outputs) {
      expect(outputOf(source), source).toBe(`=${source}`);
    }
    const rules = [
      ...conditions.map((source, i) => ({ _id: `c${i}`, inpAmount: source, outFee: '1' })),
      ...outputs.map((source, i) => ({ _id: `o${i}`, inpAmount: '', outFee: source })),
    ];
    const read = jdmToGrid(stored(rules));
    expect(formulaCells(read.doc!)).toBe(conditions.length + outputs.length);
    const written = gridToJdm(read.doc!).nodes[1]?.['content'] as {
      rules: Record<string, string>[];
    };
    expect(
      written.rules.map((rule) => ({
        _id: rule['_id'],
        inpAmount: rule['in_1'],
        outFee: rule['out_1'],
      })),
    ).toEqual(rules);

    // A formula is only checked for being there; text that starts with = is quoted.
    expect(conditionProblem({ op: 'expr', value: ' ' })).toBe(
      'type the formula, or set the condition to Any.',
    );
    expect(outputProblem(' = ')).toBe('type the formula after =, or clear the cell.');
    expect(outputProblem('= anything at all (')).toBeNull();
    expect(outputOf('"=SUM"')).toBe('"=SUM"');
    expect(sourceOfOutput('"=SUM"')).toBe('"=SUM"');
    expect(sourceOfOutput('= amount * 0.02')).toBe(' amount * 0.02');
  });

  it('does not show a document the grid cannot hold, and says why', () => {
    const reason = (content: unknown) => {
      const read = jdmToGrid(content);
      expect(read.doc).toBeUndefined();
      return read.reason;
    };
    expect(reason(stored([{ _id: 'x', inpAmount: 7, outFee: '1' }]))).toBe(
      'row 1, amount is not a text cell (7)',
    );
    expect(reason(stored([{ _id: 'x', outFee: { expr: `${'x + '.repeat(30)}1` } }]))).toHaveLength(
      'row 1, fee is not a text cell ()'.length + 58,
    );

    expect(reason(stored([], { hitPolicy: 'unique' }))).toBe('its hit policy is "unique"');
    expect(reason(stored([], { passThrough: true }))).toBe(
      'it has settings the grid does not have (passThrough)',
    );
    const columns = (inputs: unknown[]) => reason(stored([], { inputs }));
    expect(columns([{ id: 'a', field: 'amount * 2' }])).toBe(
      'an input column reads "amount * 2", which is not a plain field',
    );
    expect(columns([{ id: 'a', field: '' }])).toContain('an input column reads ""');
    expect(
      columns([
        { id: 'a', field: 'amount' },
        { id: 'b', field: 'amount' },
      ]),
    ).toBe('two input columns use the field "amount"');
    expect(
      columns([
        { id: 'a', field: 'amount' },
        { id: 'a', field: 'total' },
      ]),
    ).toBe('an input column has no id of its own');

    const graph = stored([]) as { nodes: unknown[]; edges: unknown[] };
    const more = 'it is more than one decision table between a request and a response';
    expect(reason({ ...graph, nodes: [...graph.nodes, graph.nodes[1]] })).toBe(more);
    expect(reason({ ...graph, nodes: [...graph.nodes, { id: 'f', type: 'functionNode' }] })).toBe(
      more,
    );
    expect(reason({ ...graph, edges: graph.edges.slice(0, 1) })).toBe(more);
    expect(
      reason({
        ...graph,
        nodes: [{ id: 'a', type: 'inputNode', content: { schema: '{}' } }, ...graph.nodes.slice(1)],
      }),
    ).toBe('its request or response carries settings of its own');
  });

  it('reads a document with no table in it as an empty grid, and the grid JSON as itself', () => {
    expect(jdmToGrid({ nodes: [], edges: [] })).toEqual({
      doc: { hitPolicy: 'first', inputs: ['amount'], outputs: ['result'], rules: [] },
    });
    expect(jdmToGrid(null).doc?.rules).toEqual([]);
    const legacy = jdmToGrid({
      hit_policy: 'COLLECT',
      inputs: ['qty'],
      outputs: ['tier'],
      rules: [{ when: { qty: { '>=': 10 } }, then: { tier: 'bulk' } }],
    });
    expect(legacy.doc).toMatchObject({ hitPolicy: 'collect', inputs: ['qty'], outputs: ['tier'] });
    expect(legacy.doc?.rules[0]?.when['qty']).toEqual({ op: '>=', value: '10' });
  });
});
