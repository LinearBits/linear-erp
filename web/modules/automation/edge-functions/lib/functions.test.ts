import { describe, expect, it } from 'vitest';
import {
  cloneDraft,
  countByStatus,
  draftFrom,
  EMPTY_DRAFT,
  filterFunctions,
  hasOwnEdits,
  parsePayload,
  resultText,
  RUN_HISTORY_LIMIT,
  sameDraft,
  toEdgeFunction,
  withRun,
  withTemplate,
  type EdgeFunction,
  type InvocationRun,
} from './functions';
import { DEFAULT_BODY, STARTER_TEMPLATES } from './templates';

const fn = (over: Partial<EdgeFunction>): EdgeFunction => ({
  id: 'f1',
  name: 'calc',
  description: '',
  active: true,
  scriptBody: 'function handle() {}',
  ...over,
});

describe('edge function rows', () => {
  it('reads a record, treating a missing active flag as off, as the server does', () => {
    expect(toEdgeFunction({ id: 'a', name: 'tier', script_body: 42 })).toEqual({
      id: 'a',
      name: 'tier',
      description: '',
      active: false,
      scriptBody: '',
    });
    expect(toEdgeFunction({ id: 'b', active: false }).active).toBe(false);
  });

  it('opens a blank body as the default handler', () => {
    expect(draftFrom(fn({ scriptBody: '  ' })).body).toBe(DEFAULT_BODY);
    expect(draftFrom(fn({})).body).toBe('function handle() {}');
  });

  it('clones into an unsaved copy', () => {
    expect(cloneDraft({ ...EMPTY_DRAFT, id: 'f1', name: 'calc' })).toMatchObject({
      id: '',
      name: 'calc-copy',
    });
    expect(cloneDraft(EMPTY_DRAFT).name).toBe('new-function');
  });

  it('keeps a saved function name when applying a starter', () => {
    const template = STARTER_TEMPLATES[0]!;
    expect(withTemplate(EMPTY_DRAFT, template).name).toBe(template.name);
    const saved = withTemplate({ ...EMPTY_DRAFT, id: 'f1', name: 'mine' }, template);
    expect(saved).toMatchObject({
      name: 'mine',
      description: template.description,
      body: template.body,
    });
  });
});

describe('unsaved edits', () => {
  const saved = { ...EMPTY_DRAFT, id: 'f1', name: 'calc', body: 'function handle() {}' };

  it('compares every draft field', () => {
    expect(sameDraft(saved, { ...saved })).toBe(true);
    expect(sameDraft(saved, { ...saved, active: false })).toBe(false);
    expect(sameDraft(saved, { ...saved, body: 'x' })).toBe(false);
  });

  it('counts typing as edits but not a starter applied as-is', () => {
    expect(hasOwnEdits(saved, saved)).toBe(false);
    expect(hasOwnEdits({ ...saved, description: 'typed' }, saved)).toBe(true);
    for (const template of STARTER_TEMPLATES) {
      expect(hasOwnEdits(withTemplate(EMPTY_DRAFT, template), EMPTY_DRAFT)).toBe(false);
      expect(hasOwnEdits(withTemplate(saved, template), saved)).toBe(false);
    }
    const tweaked = withTemplate(EMPTY_DRAFT, STARTER_TEMPLATES[0]!);
    expect(hasOwnEdits({ ...tweaked, body: `${tweaked.body}\n// mine` }, EMPTY_DRAFT)).toBe(true);
  });
});

describe('function list filters', () => {
  const list = [
    fn({ id: '1', name: 'tier-pricing', description: 'Discounts' }),
    fn({ id: '2', name: 'webhook', description: 'Order payloads', active: false }),
  ];

  it('counts by status', () => {
    expect(countByStatus(list)).toEqual({ all: 2, active: 1, off: 1 });
  });

  it('matches name or description and status', () => {
    expect(filterFunctions(list, 'ORDER', 'all').map((f) => f.id)).toEqual(['2']);
    expect(filterFunctions(list, 'order  webhook', 'off').map((f) => f.id)).toEqual(['2']);
    expect(filterFunctions(list, 'order  webhook', 'active')).toEqual([]);
    expect(filterFunctions(list, '', 'active').map((f) => f.id)).toEqual(['1']);
    expect(filterFunctions(list, 'tier', 'off')).toEqual([]);
  });
});

describe('invocation runs', () => {
  const run = (id: string): InvocationRun => ({
    id,
    at: 0,
    name: 'calc',
    durationMs: 3,
    ok: true,
    preview: '{}',
  });

  it('keeps the newest runs first, capped', () => {
    let history: readonly InvocationRun[] = [];
    for (let i = 0; i < RUN_HISTORY_LIMIT + 2; i += 1) history = withRun(history, run(`r${i}`));
    expect(history).toHaveLength(RUN_HISTORY_LIMIT);
    expect(history[0]?.id).toBe(`r${RUN_HISTORY_LIMIT + 1}`);
  });

  it('parses the payload, sending an empty object for blank input', () => {
    expect(parsePayload('  ')).toEqual({});
    expect(parsePayload('{"a":1}')).toEqual({ a: 1 });
    expect(() => parsePayload('{oops')).toThrow(SyntaxError);
  });

  it('formats a result indented or on one line', () => {
    expect(resultText({ a: [1] }, true)).toBe('{\n  "a": [\n    1\n  ]\n}');
    expect(resultText({ a: [1] }, false)).toBe('{"a":[1]}');
    expect(resultText(undefined, true)).toBe('null');
  });
});
