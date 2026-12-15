import { describe, expect, it } from 'vitest';
import { gridToJdm } from '../decision-table/jdm';
import {
  branchLabel,
  graphProblems,
  graphToJdm,
  isSingleTable,
  isTreeDocument,
  jdmToGraph,
  type DecisionGraph,
  type SwitchNode,
} from './graph';
import {
  connect,
  newNode,
  removeBranch,
  removeNode,
  starterGraph,
  tableAsGraph,
} from './graphEdit';
import { readExplanation, tracePath } from './trace';

const TABLE = {
  hitPolicy: 'first' as const,
  inputs: ['amount'],
  outputs: ['band'],
  rules: [
    { id: 'high', when: { amount: { op: '>' as const, value: '100' } }, then: { band: 'high' } },
    { id: 'low', when: { amount: { op: 'any' as const, value: '' } }, then: { band: 'low' } },
  ],
};

const read = (content: unknown): DecisionGraph => {
  const out = jdmToGraph(content);
  if (!out.graph) throw new Error(out.reason);
  return out.graph;
};

describe('decision tree documents', () => {
  it('round-trips the starter tree through the stored document', () => {
    const graph = starterGraph();
    expect(graphProblems(graph)).toEqual([]);
    const stored = graphToJdm(graph);
    const back = read(stored);
    expect(graphToJdm(back)).toEqual(stored);
    const gate = stored.nodes.find((n) => n['type'] === 'switchNode');
    expect(gate?.['content']).toEqual({
      hitPolicy: 'first',
      statements: [
        { id: 'large', condition: 'amount >= 1000' },
        { id: 'otherwise', condition: '' },
      ],
    });
    expect(stored.edges).toContainEqual({
      id: 'switch-large',
      sourceId: 'switch',
      targetId: 'large_orders',
      type: 'edge',
      sourceHandle: 'large',
    });
  });

  it('reads a one-table document as the plain shape the grid edits', () => {
    const graph = read(gridToJdm(TABLE, 'Bands'));
    expect(isSingleTable(graph)).toBe(true);
    const table = graph.nodes.find((n) => n.kind === 'table');
    expect(table?.kind === 'table' && table.table?.rules.map((r) => r.id)).toEqual(['high', 'low']);
  });

  it('turns a table into a tree that stores the same table', () => {
    const graph = tableAsGraph(TABLE, 'Bands');
    expect(graphProblems(graph)).toEqual([]);
    const tableNode = graphToJdm(graph).nodes.find((n) => n['type'] === 'decisionTableNode');
    const single = gridToJdm(TABLE, 'Bands').nodes.find((n) => n['type'] === 'decisionTableNode');
    expect(tableNode?.['content']).toEqual(single?.['content']);
  });

  it('keeps settings of a stored step it has no control for', () => {
    const graph = read({
      nodes: [
        { id: 'in', type: 'inputNode', name: 'Request', position: { x: 0, y: 0 } },
        {
          id: 'ex',
          type: 'expressionNode',
          name: 'Derive',
          position: { x: 1, y: 2 },
          content: {
            expressions: [{ id: 'e', key: 'total', value: 'amount * qty' }],
            passThrough: true,
            executionMode: 'single',
          },
        },
        { id: 'out', type: 'outputNode', name: 'Response', position: { x: 0, y: 0 } },
      ],
      edges: [
        { id: 'a', sourceId: 'in', targetId: 'ex' },
        { id: 'b', sourceId: 'ex', targetId: 'out' },
      ],
    });
    const ex = graphToJdm(graph).nodes.find((n) => n['id'] === 'ex');
    expect(ex?.['content']).toEqual({
      executionMode: 'single',
      expressions: [{ id: 'e', key: 'total', value: 'amount * qty' }],
      passThrough: true,
    });
  });

  it('keeps what the document, its links, branches and rows hold beyond what it edits', () => {
    const stored = {
      contentType: 'application/vnd.gorules.decision',
      settings: { validation: { inputSchema: { type: 'object' } } },
      nodes: [
        { id: 'in', type: 'inputNode', name: 'Request', position: { x: 0, y: 0 } },
        {
          id: 'sw',
          type: 'switchNode',
          name: 'Size',
          position: { x: 0, y: 0 },
          content: {
            hitPolicy: 'first',
            statements: [
              { id: 'big', condition: 'amount > 100', isDefault: false },
              { id: 'else', condition: '', isDefault: true },
            ],
          },
        },
        {
          id: 'ex',
          type: 'expressionNode',
          name: 'Tier',
          position: { x: 0, y: 0 },
          content: { expressions: [{ id: 'e', key: 'tier', value: '"big"', note: 'kept' }] },
        },
        { id: 'out', type: 'outputNode', name: 'Response', position: { x: 0, y: 0 } },
      ],
      edges: [
        { id: '1', sourceId: 'in', targetId: 'sw', label: 'start' },
        { id: '2', sourceId: 'sw', sourceHandle: 'big', targetId: 'ex' },
        { id: '3', sourceId: 'sw', sourceHandle: 'else', targetId: 'out' },
        { id: '4', sourceId: 'ex', targetId: 'out' },
      ],
    };
    const doc = graphToJdm(read(stored)) as unknown as Record<string, unknown>;
    expect(doc['contentType']).toBe(stored.contentType);
    expect(doc['settings']).toEqual(stored.settings);
    const nodes = doc['nodes'] as Record<string, unknown>[];
    const sw = nodes.find((n) => n['id'] === 'sw')?.['content'] as Record<string, unknown>;
    expect(sw['statements']).toEqual(stored.nodes[1]?.content?.statements);
    const ex = nodes.find((n) => n['id'] === 'ex')?.['content'] as Record<string, unknown>;
    expect(ex['expressions']).toEqual([{ id: 'e', key: 'tier', value: '"big"', note: 'kept' }]);
    const edges = doc['edges'] as Record<string, unknown>[];
    expect(edges.find((e) => e['id'] === '1')?.['label']).toBe('start');
  });

  it('calls a stored document a tree only when it is more than one table', () => {
    const tree = graphToJdm(starterGraph());
    expect(isTreeDocument(tree)).toBe(true);
    expect(isTreeDocument(gridToJdm(TABLE))).toBe(false);
    const unreadable = gridToJdm(TABLE) as unknown as { nodes: Record<string, unknown>[] };
    const locked = {
      ...unreadable,
      nodes: unreadable.nodes.map((n) =>
        n['type'] === 'decisionTableNode' ? { ...n, content: { rules: 'not rows' } } : n,
      ),
    };
    expect(isTreeDocument(locked)).toBe(false);
    expect(isTreeDocument({ hit_policy: 'FIRST', inputs: [], outputs: [], rules: [] })).toBe(false);
  });

  it('keeps a table the grid cannot show as stored, and still edits the tree around it', () => {
    const computed = {
      hitPolicy: 'first',
      inputs: [{ id: 'c', field: 'amount * 2', name: 'Double', type: 'expression' }],
      outputs: [{ id: 'o', field: 'x', name: 'X', type: 'expression' }],
      rules: [{ _id: 'r', c: '> 1', o: '1' }],
    };
    const graph = read({
      nodes: [
        { id: 'in', type: 'inputNode', name: 'Request' },
        { id: 't', type: 'decisionTableNode', name: 'Computed', content: computed },
        { id: 'out', type: 'outputNode', name: 'Response' },
      ],
      edges: [
        { id: 'a', sourceId: 'in', targetId: 't' },
        { id: 'b', sourceId: 't', targetId: 'out' },
      ],
    });
    const table = graph.nodes.find((n) => n.id === 't');
    expect(table?.kind === 'table' && table.table).toBeNull();
    expect(graphToJdm(graph).nodes.find((n) => n['id'] === 't')?.['content']).toEqual(computed);
  });

  it('refuses a step the platform does not run', () => {
    expect(jdmToGraph({ nodes: [{ id: 'f', type: 'functionNode' }], edges: [] }).reason).toMatch(
      /functionNode/,
    );
    expect(
      jdmToGraph({
        nodes: [{ id: 'a', type: 'inputNode' }],
        edges: [{ id: 'e', sourceId: 'a', targetId: 'gone' }],
      }).reason,
    ).toMatch(/not there/);
  });
});

describe('what keeps a tree from running', () => {
  it('names an unlinked branch, a step nothing reaches and a misplaced otherwise branch', () => {
    const base = starterGraph();
    const gate = base.nodes.find((n) => n.kind === 'switch') as SwitchNode;
    const reordered: SwitchNode = { ...gate, branches: [...gate.branches].reverse() };
    const orphan = newNode('expression', { x: 0, y: 0 });
    const graph: DecisionGraph = {
      nodes: [...base.nodes.map((n) => (n.id === gate.id ? reordered : n)), orphan],
      edges: base.edges.filter((e) => e.id !== 'switch-small'),
    };
    const messages = graphProblems(graph).map((p) => p.message);
    expect(messages).toContain('Order size, branch 1 is not linked to a step.');
    expect(messages.some((m) => m.includes('otherwise branch must be the last'))).toBe(true);
    expect(messages).toContain('Expression is not linked from any step.');
  });

  it('names a branch two share and a link from a branch that is gone', () => {
    const base = starterGraph();
    const gate = base.nodes.find((n) => n.kind === 'switch') as SwitchNode;
    const [first, second] = gate.branches;
    if (!first || !second) throw new Error('the starter switch has two branches');
    const twins: SwitchNode = { ...gate, branches: [first, { ...second, id: first.id }] };
    const messages = graphProblems({
      ...base,
      nodes: base.nodes.map((n) => (n.id === gate.id ? twins : n)),
    }).map((p) => p.message);
    expect(messages).toContain('Order size has two branches with one id.');
    expect(messages).toContain('A link leaves Order size from a branch it does not have.');
  });

  it('finds a loop and a missing response', () => {
    const graph = starterGraph();
    const looped = connect(
      { ...graph, nodes: graph.nodes.filter((n) => n.kind !== 'response') },
      'large_orders',
      'switch',
    );
    const messages = graphProblems(looped).map((p) => p.message);
    expect(messages).toContain('A tree has exactly one response step.');
    expect(messages.some((m) => m.includes('loop'))).toBe(true);
  });

  it('checks the fields an expression sets', () => {
    const ex = newNode('expression', { x: 0, y: 0 });
    if (ex.kind !== 'expression') throw new Error('not an expression');
    const bad = {
      ...ex,
      rows: [
        { id: '1', key: 'in', value: '1' },
        { id: '2', key: 'total', value: '' },
      ],
    };
    const messages = graphProblems({ nodes: [bad], edges: [] }).map((p) => p.message);
    expect(messages).toContain('Expression: "in" is not a field name.');
    expect(messages).toContain('Expression: total has no value.');
  });
});

describe('editing links', () => {
  it('gives a branch one next step and refuses links into the request', () => {
    const graph = starterGraph();
    const rerouted = connect(graph, 'switch', 'response', 'large');
    const fromLarge = rerouted.edges.filter((e) => e.source === 'switch' && e.branch === 'large');
    expect(fromLarge.map((e) => e.target)).toEqual(['response']);
    expect(connect(graph, 'switch', 'request', 'large')).toBe(graph);
    expect(connect(graph, 'switch', 'response', 'no-such-branch')).toBe(graph);
    expect(connect(graph, 'response', 'switch')).toBe(graph);
  });

  it('removes a step or a branch with the links that touched it', () => {
    const graph = starterGraph();
    expect(removeNode(graph, 'switch').edges.some((e) => e.source === 'switch')).toBe(false);
    const gate = graph.nodes.find((n) => n.kind === 'switch') as SwitchNode;
    const trimmed = removeBranch(graph, gate, 'large');
    expect(trimmed.edges.some((e) => e.branch === 'large')).toBe(false);
    const after = trimmed.nodes.find((n) => n.id === 'switch') as SwitchNode;
    expect(after.branches.map((b) => b.id)).toEqual(['otherwise']);
    expect(branchLabel(after, after.branches[0]!)).toBe('Otherwise');
    expect(branchLabel({ ...after, hitPolicy: 'collect' }, after.branches[0]!)).toBe('Always');
  });
});

describe('the path a decision took', () => {
  it('lights the steps that ran and the branch followed', () => {
    const graph = starterGraph();
    const answer = readExplanation({
      result: { discount_percent: 10 },
      duration: '120µs',
      trace: [
        {
          nodeId: 'large_orders',
          name: 'Large order discount',
          type: 'decisionTableNode',
          order: 2,
          matchedRules: ['gold'],
        },
        { nodeId: 'request', name: 'Request', type: 'inputNode', order: 0 },
        { nodeId: 'switch', name: 'Order size', type: 'switchNode', order: 1, branches: ['large'] },
        { nodeId: 'response', name: 'Response', type: 'outputNode', order: 3 },
      ],
    });
    expect(answer.trace.map((s) => s.nodeId)).toEqual([
      'request',
      'switch',
      'large_orders',
      'response',
    ]);
    const path = tracePath(graph, answer.trace);
    expect([...path.edges].sort()).toEqual(['large-response', 'request-switch', 'switch-large']);
    expect(path.nodes.has('small_orders')).toBe(false);
    expect(path.rows.get('large_orders')).toEqual(new Set(['gold']));
  });

  it('reads an answer without a trace as no steps', () => {
    expect(readExplanation({ result: { ok: true } })).toEqual({
      result: { ok: true },
      trace: [],
      duration: '',
    });
  });
});
