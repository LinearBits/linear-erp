// @vitest-environment happy-dom
import { act, renderHook } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import type { DecisionTableRow } from '../lib/logicStudio';
import { gridToJdm } from './jdm';
import { DECISION_TABLE_STARTERS } from './starters';
import { useTableDraft } from './useTableDraft';

const saved: DecisionTableRow = {
  id: 'dt_1',
  name: '',
  content: { hit_policy: 'FIRST', inputs: ['amount'], outputs: ['discount'], rules: [] },
  state: 'published',
  version: 4,
};

describe('the decision table in the studio editor', () => {
  it('starts as a new table from the first starter', () => {
    const { result } = renderHook(() => useTableDraft());
    expect(result.current.id).toBe('');
    expect(result.current.name).toBe('');
    expect(result.current.doc).toBe(DECISION_TABLE_STARTERS[0]?.doc);
  });

  it('loads a saved table under a new session, named by its id when it has no name', () => {
    const { result } = renderHook(() => useTableDraft());
    const before = result.current.session;
    act(() => result.current.edit(saved));
    expect(result.current.id).toBe('dt_1');
    expect(result.current.name).toBe('dt_1');
    expect(result.current.doc.inputs).toEqual(['amount']);
    expect(result.current.session).toBeGreaterThan(before);
    act(() => result.current.startNew());
    expect(result.current.id).toBe('');
  });

  it('loads a stored decision document as the grid it was saved from', () => {
    const { result } = renderHook(() => useTableDraft());
    const starter = DECISION_TABLE_STARTERS[1]!;
    act(() =>
      result.current.edit({
        ...saved,
        name: 'Routing',
        content: gridToJdm(starter.doc, 'Routing'),
      }),
    );
    expect(result.current.doc).toEqual(starter.doc);
    expect(result.current.locked).toBeNull();
    expect(result.current.dirty).toBe(false);
  });

  it('locks a stored table the grid cannot show instead of loading another one', () => {
    const { result } = renderHook(() => useTableDraft());
    const content = gridToJdm(DECISION_TABLE_STARTERS[0]!.doc, 'Tiers') as unknown as {
      nodes: { content?: { hitPolicy: string; rules: Record<string, string>[] } }[];
    };
    // A formula is a cell of the grid: the table opens with it as stored.
    content.nodes[1]!.content!.rules[0]!['out_1'] = 'amount * 0.15';
    act(() => result.current.edit({ ...saved, name: 'Tiers', content }));
    expect(result.current.locked).toBeNull();
    expect(result.current.doc.rules[0]?.then['discount_percent']).toBe('=amount * 0.15');
    expect(result.current.dirty).toBe(false);

    content.nodes[1]!.content!.hitPolicy = 'unique';
    act(() => result.current.edit({ ...saved, name: 'Tiers', content }));
    expect(result.current.id).toBe('dt_1');
    expect(result.current.locked).toEqual({ content, reason: 'its hit policy is "unique"' });
    expect(result.current.dirty).toBe(false);
    act(() => result.current.startNew());
    expect(result.current.locked).toBeNull();
  });

  it('adopts a created table only while the editor still holds the table that was saved', () => {
    const { result } = renderHook(() => useTableDraft());
    const doc = result.current.doc;
    const savedIn = result.current.session;
    act(() => result.current.saved(savedIn, { name: 'A', doc }, { id: 'dt_new', version: 1 }));
    expect(result.current.id).toBe('dt_new');
    expect(result.current.version).toBe(1);

    act(() => result.current.startNew());
    const late = result.current.session;
    act(() => result.current.startNew());
    act(() => result.current.saved(late, { name: 'B', doc }, { id: 'dt_late', version: 1 }));
    expect(result.current.id).toBe('');
    expect(result.current.version).toBeNull();
  });

  it('bases the next update on the version it loaded, then on the one it saved', () => {
    const { result } = renderHook(() => useTableDraft());
    act(() => result.current.edit(saved));
    expect(result.current.version).toBe(4);
    const session = result.current.session;
    const doc = result.current.doc;
    act(() => result.current.saved(session, { name: 'dt_1', doc }, { id: 'dt_1', version: 5 }));
    expect(result.current.version).toBe(5);
    act(() => result.current.startNew());
    expect(result.current.version).toBeNull();
  });

  it('is dirty while the name, the document or unparsed JSON differ from the last load or save', () => {
    const { result } = renderHook(() => useTableDraft());
    expect(result.current.dirty).toBe(false);
    act(() => result.current.setName('Tiers'));
    expect(result.current.dirty).toBe(true);
    act(() => result.current.setName(''));
    expect(result.current.dirty).toBe(false);

    act(() => result.current.edit(saved));
    act(() => result.current.setName('Tiers'));
    const session = result.current.session;
    act(() =>
      result.current.saved(
        session,
        { name: 'Tiers', doc: result.current.doc },
        { id: 'dt_1', version: 5 },
      ),
    );
    expect(result.current.dirty).toBe(false);

    act(() => result.current.setJsonPending(true));
    expect(result.current.dirty).toBe(true);
    act(() => result.current.startNew());
    expect(result.current.jsonPending).toBe(false);
    expect(result.current.dirty).toBe(false);
  });
});
