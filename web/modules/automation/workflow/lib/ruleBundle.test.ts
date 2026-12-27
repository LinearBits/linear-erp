import { describe, expect, it } from 'vitest';
import {
  knownSteps,
  parseRuleBundle,
  revisionVersion,
  runsFrom,
  standingOf,
  tablesInUse,
  tablesNotInUse,
} from './ruleBundle';
import { ruleRuns } from './ruleStanding';

const table = (id: string) => ({ id, name: id, content: { nodes: [], edges: [] }, version: 1 });
const step = (id: string, type: string, tableId?: string) => ({
  id,
  name: id,
  type,
  ...(tableId === undefined ? {} : { metadata: { tableId } }),
});

describe('a rule as its editor gets it', () => {
  it('reads tables, steps, fields and what is published', () => {
    const bundle = parseRuleBundle({
      key: 'pricing.resolve',
      title: 'Pricing resolution',
      source: 'company_override',
      tables: [table('t1')],
      graph: { nodes: [step('in', 'logic-input'), step('qty', 'decision-table', 't1')], edges: [] },
      inputSchema: { properties: { quantity: { type: 'number', title: 'Quantity' } } },
      outputSchema: { properties: { price: { type: 'number' } } },
      publishedRevisionId: 'r1',
      hasUnpublishedChanges: true,
    });
    expect(bundle.source).toBe('company');
    expect(bundle.nodes.map((node) => node.tableId)).toEqual(['', 't1']);
    // What the table reads is what the rule is told, unless the server says otherwise.
    expect(bundle.tableInputs).toEqual(bundle.inputs);
    expect([bundle.steps, bundle.standardSteps]).toEqual([[], true]);
    expect(bundle.inputs[0]).toMatchObject({ path: 'quantity', label: 'Quantity', kind: 'number' });
    expect(bundle.publishedRevisionId).toBe('r1');
    expect(parseRuleBundle(null).tables).toEqual([]);
  });

  it('reads the steps around the table, what is left out of them, and its own words', () => {
    const line = (id: string, more: object) => ({ id, type: id, title: id, what: id, ...more });
    const bundle = parseRuleBundle({
      key: 'pricing.resolve',
      source: 'company_override',
      steps: [line('base', { optional: false }), line('qty', { table: 't1' })],
      missingSteps: [line('list', { optional: true, without: 'Price lists do not count' })],
      standardSteps: false,
      graphVersion: 'v7',
      example: true,
      switch: { flag: 'pricing_rules', on: false, set: true },
      hook: { when: 'When an item is priced' },
      inputSchema: { required: ['quantity'], properties: { quantity: { type: 'number' } } },
      tableInputSchema: { properties: { base_price: { type: 'number', title: 'Price so far' } } },
    });
    expect(bundle).toMatchObject({
      standardSteps: false,
      graphVersion: 'v7',
      example: true,
      switch: { flag: 'pricing_rules', on: false, set: true },
      hook: { when: 'When an item is priced' },
      required: ['quantity'],
    });
    expect(bundle.tableInputs.map((field) => field.label)).toEqual(['Price so far']);
    expect(bundle.inputs.map((field) => field.path)).toEqual(['quantity']);
    expect(knownSteps(bundle).map((step) => step.id)).toEqual(['base', 'qty', 'list']);
    expect(knownSteps(null)).toEqual([]);
    expect(standingOf(bundle)).toMatchObject({ example: true, switch: { set: true } });
  });

  it('tells the tables the rule reads from the ones it left behind', () => {
    const bundle = parseRuleBundle({
      source: 'company_override',
      tables: [table('old'), table('new')],
      graph: { nodes: [step('qty', 'decision-table', 'new')], edges: [] },
    });
    expect(tablesInUse(bundle).map((t) => t.id)).toEqual(['new']);
    expect(tablesNotInUse(bundle).map((t) => t.id)).toEqual(['old']);

    const oneTable = parseRuleBundle({
      source: 'company_override',
      tables: [table('first'), table('second')],
    });
    expect(tablesInUse(oneTable).map((t) => t.id)).toEqual(['first']);
    expect(tablesNotInUse(oneTable).map((t) => t.id)).toEqual(['second']);
  });

  it('takes a step that names the inherited table as reading the first one', () => {
    const inherited = parseRuleBundle({
      source: 'platform_default',
      tables: [table('platform-default')],
      graph: { nodes: [step('route', 'decision-table', 'platform-default')], edges: [] },
    });
    expect(tablesInUse(inherited)).toHaveLength(1);
    expect(tablesNotInUse(inherited)).toEqual([]);
  });

  it.each([
    ['sales.credit_check', 'platform_default', '', false, 'here'],
    ['sales.credit_check', 'company_override', '', true, 'standard'],
    ['sales.credit_check', 'company_override', 'r1', false, 'here'],
    ['sales.credit_check', 'company_override', 'r1', true, 'revision'],
    ['sales.credit_check', 'platform_default', 'r1', true, 'revision'],
    ['record.salesorder.create', 'company_override', '', true, 'nothing'],
    ['custom.shipping', 'company_override', '', true, 'nothing'],
  ])('finds what decides for %s (%s, revision "%s")', (key, source, revision, changed, from) => {
    const bundle = parseRuleBundle({
      key,
      source,
      publishedRevisionId: revision,
      hasUnpublishedChanges: changed,
    });
    expect(runsFrom(bundle)).toBe(from);
  });

  it('says whose version runs as the catalog does', () => {
    const runs = (source: string, publishedRevisionId: string) =>
      ruleRuns(
        standingOf(parseRuleBundle({ key: 'sales.credit_check', source, publishedRevisionId })),
      );
    expect(runs('platform_default', '')).toBe('erp');
    expect(runs('tenant_override', '')).toBe('workspace');
    expect(runs('company_override', '')).toBe('erp');
    expect(runs('company_override', 'r1')).toBe('own');
    // The draft was thrown away, and the published revision still decides.
    expect(runs('platform_default', 'r1')).toBe('own');
  });

  it('finds the table a published revision reads, and its steps', () => {
    const content = {
      graph: { nodes: [step('qty', 'decision-table', 'b')] },
      tables: [table('a'), table('b')],
    };
    const { tables, nodes } = revisionVersion(content);
    expect(tables.map((t) => t.id)).toEqual(['b']);
    expect(nodes.map((node) => node.type)).toEqual(['decision-table']);
    expect(revisionVersion({ tables: [table('a')] }).tables.map((t) => t.id)).toEqual(['a']);
    expect(revisionVersion(undefined)).toEqual({ tables: [], nodes: [] });
  });
});
