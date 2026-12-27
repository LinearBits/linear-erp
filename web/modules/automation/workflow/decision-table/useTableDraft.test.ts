// @vitest-environment happy-dom
import { act, renderHook } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { starterGraph } from '../decision-graph/graphEdit';
import type { DecisionTableRow } from '../lib/logicStudio';
import { gridToJdm } from './jdm';
import type { DecisionTableDoc } from './model';
import { DECISION_TABLE_STARTERS } from './starters';
import { draftContent, useTableDraft } from './useTableDraft';

const TIERS = DECISION_TABLE_STARTERS[0]!.doc;
const ROUTING = DECISION_TABLE_STARTERS[1]!.doc;

const saved: DecisionTableRow = {
  id: 'dt_1',
  name: '',
  content: gridToJdm(ROUTING, 'Routing'),
  state: 'published',
  version: 4,
};

const start = () => renderHook(() => useTableDraft()).result;

describe('the decision table in the rule’s editor', () => {
  it('holds nothing, and nothing to lose, until a table is loaded', () => {
    const draft = start();
    expect(draft.current).toMatchObject({ open: false, dirty: false, unsaved: false, id: '' });
  });

  it('loads a saved table as the grid it was saved from, under a new session', () => {
    const draft = start();
    const before = draft.current.session;
    act(() => draft.current.edit(saved));
    expect(draft.current).toMatchObject({
      open: true,
      id: 'dt_1',
      name: 'dt_1',
      dirty: false,
      unsaved: false,
      locked: null,
    });
    expect(draft.current.doc).toEqual(ROUTING);
    expect(draft.current.session).toBeGreaterThan(before);
    act(() => draft.current.close());
    expect(draft.current).toMatchObject({ open: false, id: '', dirty: false });
  });

  it('starts from a copy, which is not saved but is lost work only once it changes', () => {
    const draft = start();
    act(() => draft.current.startFrom('Tiers', gridToJdm(TIERS, 'Tiers')));
    expect(draft.current).toMatchObject({ id: '', dirty: false, unsaved: true, name: 'Tiers' });
    expect(draft.current.doc).toEqual(TIERS);
    act(() => draft.current.setDoc({ ...TIERS, rules: TIERS.rules.slice(1) }));
    expect(draft.current.dirty).toBe(true);
  });

  it('starts a new rule as work that is not saved', () => {
    const draft = start();
    act(() => draft.current.startNew('Large orders', { doc: TIERS }));
    expect(draft.current).toMatchObject({ dirty: true, unsaved: true, name: 'Large orders' });
    act(() => draft.current.startNew('Tree', { graph: starterGraph() }));
    expect(draft.current.graph).not.toBeNull();
  });

  it('locks a stored table neither editor can show instead of loading another one', () => {
    const draft = start();
    const content = gridToJdm(TIERS, 'Tiers') as unknown as {
      nodes: { content?: { hitPolicy: string; rules: Record<string, string>[] } }[];
    };
    content.nodes[1]!.content!.rules[0]!['out_1'] = 'amount * 0.15';
    act(() => draft.current.edit({ ...saved, name: 'Tiers', content }));
    expect(draft.current.locked).toBeNull();
    expect(draft.current.doc.rules[0]?.then['discount_percent']).toBe('=amount * 0.15');
    expect(draft.current.dirty).toBe(false);

    content.nodes[1]!.content!.hitPolicy = 'unique';
    act(() => draft.current.edit({ ...saved, name: 'Tiers', content }));
    expect(draft.current.locked).toEqual({ content, reason: 'its hit policy is "unique"' });
    expect(draft.current.unsaved).toBe(false);
    expect(draftContent(draft.current)).toBe(content);
  });

  it('adopts a created table only while the editor still holds the table that was saved', () => {
    const draft = start();
    act(() => draft.current.startNew('A', { doc: TIERS }));
    const first = draft.current.session;
    act(() => draft.current.saved(first, { name: 'A', doc: TIERS }, { id: 'dt_new', version: 1 }));
    expect(draft.current).toMatchObject({ id: 'dt_new', version: 1, unsaved: false });

    act(() => draft.current.startNew('B', { doc: TIERS }));
    act(() => draft.current.saved(first, { name: 'A', doc: TIERS }, { id: 'dt_late', version: 1 }));
    expect(draft.current).toMatchObject({ id: '', version: null, unsaved: true });
  });

  it('is dirty while the name, a cell or unparsed JSON differ from the last load or save', () => {
    const draft = start();
    act(() => draft.current.edit({ ...saved, name: 'Routing' }));
    act(() => draft.current.setName('Approvals'));
    expect(draft.current.dirty).toBe(true);
    act(() => draft.current.setName('Routing'));
    expect(draft.current.dirty).toBe(false);

    const [first, ...rest] = ROUTING.rules;
    const half: DecisionTableDoc = {
      ...ROUTING,
      rules: [
        { ...first!, when: { ...first!.when, department: { op: '==', value: '' } } },
        ...rest,
      ],
    };
    act(() => draft.current.setDoc(half));
    expect(draft.current.dirty).toBe(true);
    act(() =>
      draft.current.saved(
        draft.current.session,
        { name: 'Routing', doc: half },
        { id: 'dt_1', version: 5 },
      ),
    );
    expect(draft.current).toMatchObject({ dirty: false, version: 5 });

    act(() => draft.current.setJsonPending(true));
    expect(draft.current.dirty).toBe(true);
    act(() => draft.current.edit(saved));
    expect(draft.current).toMatchObject({ jsonPending: false, dirty: false });
  });

  it('turns a table into a tree of the same table, and back', () => {
    const draft = start();
    act(() => draft.current.edit({ ...saved, name: 'Routing' }));
    act(() => draft.current.toTree());
    expect(draft.current.graph?.nodes).toHaveLength(3);
    act(() => draft.current.toTable(ROUTING));
    expect(draft.current.graph).toBeNull();
    expect(draft.current.dirty).toBe(false);
  });
});
