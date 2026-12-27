// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { connectErpWorkspace, resetErpSessionForTests } from '@erp-platform/api/session';
import {
  exitWords,
  instantiateTemplate,
  listTemplates,
  parseTemplate,
  parseTemplates,
} from './templates';

const trigger = {
  id: 'start',
  type: 'receive-erp-event',
  name: 'When an invoice is overdue',
  position: { x: 0, y: 0 },
  inputs: [{ name: 'eventName', value: 'invoice.overdue', type: 'string' }],
};
const delay = {
  id: 'wait',
  type: 'workflow-delay',
  name: 'Wait a day',
  position: { x: 300, y: 0 },
  inputs: [{ name: 'delayMs', value: 86_400_000, type: 'number' }],
};

describe('template records', () => {
  it('reads a template with its steps, trigger first, and only the tags people read', () => {
    const template = parseTemplate({
      id: 'overdue',
      name: ' Chase overdue invoices ',
      description: 'Remind the customer.',
      builtin: true,
      tags: ['finance', 'from-template:x', '', 'invoices'],
      trigger: 'invoice.overdue',
      nodes: [delay, trigger, { id: 'broken' }],
    });
    expect(template).toMatchObject({
      id: 'overdue',
      name: 'Chase overdue invoices',
      source: 'builtin',
      tags: ['finance', 'invoices'],
      trigger: 'invoice.overdue',
    });
    expect(template?.steps.map((s) => [s.id, s.kind])).toEqual([
      ['start', 'trigger'],
      ['wait', 'delay'],
    ]);
  });

  it('says which answer leads to a step, and nothing where several ways do', () => {
    const step = (id: string) => ({ ...delay, id, name: id });
    const { steps } = parseTemplate({
      id: 'margin',
      nodes: [
        trigger,
        {
          id: 'low',
          type: 'erp-condition',
          name: 'Margin low?',
          inputs: [{ name: 'cel_expression', value: 'new_margin < 15', type: 'string' }],
        },
        step('Tell'),
        step('Then'),
        step('Labels'),
        step('Both'),
      ],
      edges: [
        { id: '1', source: 'start', target: 'low' },
        { id: '2', source: 'low', target: 'Tell', sourceOutput: 'true' },
        { id: '3', source: 'Tell', target: 'Then' },
        { id: '4', source: 'low', target: 'Labels', sourceOutput: 'false' },
        { id: '5', source: 'Then', target: 'Both' },
        { id: '6', source: 'Labels', target: 'Both' },
      ],
    })!;
    expect(steps.map((s, i) => `${exitWords(s, steps[i - 1])}${s.title}`)).toEqual([
      'When an invoice is overdue',
      'Margin low?',
      'When “Yes”: Tell',
      'Then',
      'When “No” at “Margin low?”: Labels',
      'Both',
    ]);
  });

  it('tells the sources apart by flag and id prefix', () => {
    expect(parseTemplate({ id: 'platform-wf:a' })?.source).toBe('platform');
    expect(parseTemplate({ id: 'tenant-wf:a' })?.source).toBe('workspace');
    expect(parseTemplate({ id: 'saved-1' })?.source).toBe('company');
    expect(parseTemplate({ id: 'saved-1' })?.name).toBe('Untitled template');
    expect(parseTemplate({ name: 'no id' })).toBeNull();
  });

  it('lists the organization’s own templates first, then by name', () => {
    const list = parseTemplates({
      templates: [
        { id: 'b', name: 'Beta', builtin: true },
        { id: 'a', name: 'alpha', builtin: true },
        { id: 'mine', name: 'Zed' },
        { id: 'platform-wf:p', name: 'Platform' },
      ],
    });
    expect(list.map((t) => t.id)).toEqual(['mine', 'platform-wf:p', 'a', 'b']);
    expect(parseTemplates(null)).toEqual([]);
  });
});

describe('templates API', () => {
  type Call = { path: string; init: RequestInit };

  function installFetch(answer: (path: string, init: RequestInit) => Response) {
    const calls: Call[] = [];
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = new URL(String(input), 'http://api.test');
      const call = { path: `${url.pathname}${url.search}`, init: init ?? {} };
      calls.push(call);
      return answer(call.path, call.init);
    });
    return calls;
  }

  beforeEach(() => {
    window.localStorage.clear();
    resetErpSessionForTests();
    connectErpWorkspace({ tenantId: 't1' }, 'pad-user');
  });

  afterEach(() => {
    vi.restoreAllMocks();
    resetErpSessionForTests();
  });

  it('lists the gallery and creates a workflow from a starter, keeping its id readable', async () => {
    const calls = installFetch((path) =>
      path.endsWith('/instantiate')
        ? Response.json(
            { data: { id: 'wf-9', name: 'Chase', enabled: false, nodes: [trigger], edges: [] } },
            { status: 201 },
          )
        : Response.json({ data: { templates: [{ id: 'platform-wf:chase', name: 'Chase' }] } }),
    );
    const list = await listTemplates();
    expect(list[0]?.source).toBe('platform');
    const doc = await instantiateTemplate('platform-wf:chase');
    expect(doc).toMatchObject({ id: 'wf-9', enabled: false });
    expect(calls[1]?.path).toBe(
      '/api/v1/workflow/tenants/t1/canvas/templates/platform-wf:chase/instantiate',
    );
    expect(JSON.parse(String(calls[1]?.init.body))).toEqual({});
    await instantiateTemplate('a/b', ' My copy ');
    expect(calls[2]?.path).toBe('/api/v1/workflow/tenants/t1/canvas/templates/a%2Fb/instantiate');
    expect(JSON.parse(String(calls[2]?.init.body))).toEqual({ name: 'My copy' });
  });
});
