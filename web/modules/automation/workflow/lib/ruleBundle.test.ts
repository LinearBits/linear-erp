import { describe, expect, it } from 'vitest';
import {
  parseRuleBundle,
  revisionTables,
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
    expect(bundle.steps.map((s) => s.tableId)).toEqual(['', 't1']);
    expect(bundle.inputs[0]).toMatchObject({ path: 'quantity', label: 'Quantity', kind: 'number' });
    expect(bundle.publishedRevisionId).toBe('r1');
    expect(parseRuleBundle(null).tables).toEqual([]);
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

  it('finds the table a published revision reads', () => {
    const content = {
      graph: { nodes: [step('qty', 'decision-table', 'b')] },
      tables: [table('a'), table('b')],
    };
    expect(revisionTables(content).map((t) => t.id)).toEqual(['b']);
    expect(revisionTables({ tables: [table('a')] }).map((t) => t.id)).toEqual(['a']);
    expect(revisionTables(undefined)).toEqual([]);
  });
});
