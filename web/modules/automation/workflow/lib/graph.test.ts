import { describe, expect, it } from 'vitest';
import { WorkflowGraphError } from './errors';
import {
  backendGraphToCanvas,
  backendNodeToCanvas,
  canvasGraphToBackend,
  canvasNodeToBackend,
  createWorkflowNode,
} from './graph';
import { connectionRejection } from './graphConnections';
import { exitsOf } from './stepKinds';
import type { BackendGraph, BackendNode, WorkflowNode } from './types';

const at = { x: 10, y: 20 };

function node(
  id: string,
  type: string,
  inputs: Record<string, unknown>,
  extra: Partial<BackendNode> = {},
): BackendNode {
  return {
    id,
    type,
    name: id,
    position: at,
    inputs: Object.entries(inputs).map(([name, value]) => ({ name, value, type: 'string' })),
    ...extra,
  };
}

function edited(step: WorkflowNode, data: Partial<WorkflowNode['data']>): WorkflowNode {
  return { ...step, data: { ...step.data, ...data } };
}

describe('loading a stored workflow', () => {
  it('gives every executor type its editor', () => {
    const steps = [
      node('manual', 'receive-scheduled-trigger', { scheduleExpression: 'manual-execution' }),
      node('daily', 'receive-scheduled-trigger', {
        scheduleExpression: '0 0 * * *',
        timezone: 'Asia/Riyadh',
      }),
      node('paid', 'receive-erp-event', {
        eventName: 'entity.status_changed',
        entityType: 'Invoice',
        toStatus: 'paid',
      }),
      node('big', 'erp-condition', { cel_expression: 'entity.total > 1000' }),
      node('wait', 'workflow-delay', { delayMs: 7_200_000 }),
      node(
        'invoice',
        'erp-create-entity',
        { entityType: 'Invoice', data: { total: 5 } },
        { data: { actionType: 'create_invoice' } },
      ),
      node('js', 'logic:core.code_js', { code: 'return 1' }, { data: { _studioKind: 'script' } }),
      node(
        'done',
        'logic-output',
        { result: { value: 'ok' } },
        { data: { _studioKind: 'output' } },
      ),
      node('table', 'decision-table', { tableId: 'dt-1', input: { amount: 50 } }),
      node('wait_signal', 'logic-wait-signal', { signalName: 'approved' }),
    ].map(backendNodeToCanvas);

    expect(steps.map((s) => s.type)).toEqual([
      'trigger',
      'trigger',
      'trigger',
      'condition',
      'delay',
      'action',
      'script',
      'output',
      'action',
      'logic',
    ]);
    expect(steps[0]?.data.event).toBe('manual');
    expect(steps[1]?.data).toMatchObject({ event: 'cron.daily', cronTimezone: 'Asia/Riyadh' });
    expect(steps[2]?.data).toMatchObject({
      event: 'entity.status_changed',
      entityType: 'Invoice',
      toStatus: 'paid',
    });
    expect(steps[3]?.data.conditions).toEqual({
      source: '',
      match: 'all',
      lines: [{ field: 'total', compare: 'gt', value: { from: 'fixed', value: 1000 } }],
    });
    expect(steps[4]?.data).toMatchObject({ delayAmount: 2, delayUnit: 'h' });
    expect(steps[5]?.data).toMatchObject({
      actionType: 'create_invoice',
      params: { data: { total: 5 } },
    });
    expect(steps[6]?.data).toMatchObject({ scriptLanguage: 'js', scriptCode: 'return 1' });
    expect(steps[7]?.data.result).toBe('ok');
    expect(steps[8]?.data).toMatchObject({
      actionType: 'decision_table',
      params: { tableId: 'dt-1', input: { amount: 50 } },
    });
    expect(steps[9]?.data.backendType).toBe('logic-wait-signal');
  });

  it('decodes legacy decision-table metadata.tableId into editable action params', () => {
    const step = backendNodeToCanvas(
      node('dt', 'decision-table', { input: {} }, { metadata: { tableId: 'dt-meta-1' } }),
    );
    expect(step.type).toBe('action');
    expect(step.data).toMatchObject({
      actionType: 'decision_table',
      params: { tableId: 'dt-meta-1', input: {} },
    });
  });

  it('reads a branch saved by the designer, cases in their saved order', () => {
    const branch = backendNodeToCanvas(
      node(
        'route',
        'switch-fork',
        { value: true, selector: '{{entity.status}}', cases: 2, case_1: 'open', case_2: 'paid' },
        {
          data: {
            _studioKind: 'branch',
            cases: [
              { id: 'case_2', label: 'Paid' },
              { id: 'case_1', label: 'Open' },
            ],
          },
        },
      ),
    );
    expect(branch.type).toBe('branch');
    expect(branch.data.cases).toEqual([
      { id: 'case_2', label: 'Paid', match: 'paid' },
      { id: 'case_1', label: 'Open', match: 'open' },
    ]);
    expect(exitsOf('branch', branch.data).ports.map((p) => p.id)).toEqual([
      'case_2',
      'case_1',
      'default',
    ]);
  });

  it('uses the saved action as the hint between actions of one executor type', () => {
    const update = (hint?: string) =>
      backendNodeToCanvas(
        node(
          'a',
          'erp-update-entity',
          { entityType: 'Task', entityId: 't1', data: {} },
          hint ? { data: { actionType: hint } } : {},
        ),
      );
    expect(update().data).toMatchObject({
      actionType: 'update_record',
      params: { entityType: 'Task', entityId: 't1' },
    });
    expect(update('assign_task').data.actionType).toBe('assign_task');
  });

  it('loads module lifecycle actions as record_action and keeps unknown nodes read-only', () => {
    const approval = backendNodeToCanvas(
      node('x', 'erp-record-action', { entityType: 'Invoice', action: 'approve' }),
    );
    expect(approval.type).toBe('action');
    expect(approval.data.actionType).toBe('record_action');

    const unknown = backendNodeToCanvas(node('y', 'vendor-custom-step', { key: 'val' }));
    expect(unknown.type).toBe('logic');
    expect(unknown.data.backendType).toBe('vendor-custom-step');
  });
});

describe('saving', () => {
  const stored: BackendGraph = {
    nodes: [
      node(
        'start',
        'receive-erp-event',
        { eventName: 'invoice.paid' },
        { metadata: { owner: 'x' } },
      ),
      node(
        'mail',
        'send-email',
        { to: 'ops@co.com', subject: 'Paid', priority: 'high' },
        {
          description: 'kept',
          outputs: [{ name: 'messageId', type: 'string' }],
          metadata: { retries: '2', timeoutMs: '5000' },
          data: {
            _studioKind: 'action',
            actionType: 'send_email',
            color: '#fff',
            reviewer: 'kept',
          },
        },
      ),
      node('legacy', 'decision-table', { logicKey: 'pricing' }),
    ],
    edges: [
      { id: 'e1', source: 'start', target: 'mail', sourceOutput: '', targetInput: '' },
      {
        id: 'e2',
        source: 'mail',
        target: 'legacy',
        sourceOutput: 'result',
        targetInput: 'payload',
        label: 'then',
      },
    ],
    view: { viewport: { x: 1, y: 2, zoom: 1 } },
  };

  it('writes an untouched graph back exactly as it was read', () => {
    const saved = canvasGraphToBackend(backendGraphToCanvas(stored));
    expect(saved.nodes).toEqual(stored.nodes);
    expect(saved.edges).toEqual(stored.edges);
    expect(saved.view).toEqual({ viewport: { x: 1, y: 2, zoom: 1 }, annotations: [] });
  });

  it('changes only the inputs an edit touched and keeps what no editor covers', () => {
    const graph = backendGraphToCanvas(stored);
    const mail = graph.nodes.find((n) => n.id === 'mail');
    if (!mail) throw new Error('missing step');
    const saved = canvasNodeToBackend(
      edited(mail, { title: 'Tell ops', params: { ...mail.data.params, subject: 'Invoice paid' } }),
    );
    expect(saved).toMatchObject({
      name: 'Tell ops',
      type: 'send-email',
      description: 'kept',
      outputs: [{ name: 'messageId', type: 'string' }],
      metadata: { retries: '2', timeoutMs: '5000' },
      data: { _studioKind: 'action', actionType: 'send_email', color: '#fff', reviewer: 'kept' },
    });
    expect(saved.inputs).toEqual([
      { name: 'to', value: 'ops@co.com', type: 'string' },
      { name: 'subject', value: 'Invoice paid', type: 'string' },
      { name: 'priority', value: 'high', type: 'string' },
    ]);
  });

  it('starts a new node when a step changes what it does', () => {
    const mail = backendGraphToCanvas(stored).nodes.find((n) => n.id === 'mail');
    if (!mail) throw new Error('missing step');
    const saved = canvasNodeToBackend(
      edited(mail, { actionType: 'post_slack', params: { channelId: '#ops', text: 'Paid' } }),
    );
    expect(saved.type).toBe('bot-send-message-slack');
    expect(saved.description).toBeUndefined();
    expect(saved.outputs).toBeUndefined();
    expect(saved.inputs).toEqual([
      { name: 'channelId', value: '#ops', type: 'string' },
      { name: 'text', value: 'Paid', type: 'string' },
    ]);
    expect(saved.metadata).toEqual({ retries: '2' });
  });

  it('writes a changed condition anew, leaving nothing of how it was stored', () => {
    const inputsOf = (step: WorkflowNode) =>
      Object.fromEntries(
        (canvasNodeToBackend(step).inputs ?? []).map(({ name, value }) => [name, value]),
      );
    const stored = {
      cel_expression: 'total != null && total > 1000 && status == "open"',
      input: '{{node.find.outputs.record}}',
    };
    const typed = backendNodeToCanvas(node('if', 'erp-condition', stored));
    expect(typed.data.expression).toBe(stored.cel_expression);
    expect(inputsOf(edited(typed, { expression: 'total > 5' }))).toEqual({
      cel_expression: 'total > 5',
      input: stored.input,
    });

    const list = backendNodeToCanvas(
      node('if', 'erp-condition', { ...stored, input: '{{node.find.outputs}}', note: 'mine' }),
    );
    expect(list.data.conditions?.source).toBe('find');
    // Another title is no other condition.
    expect(inputsOf(edited(list, { title: 'Large and open' }))).toEqual({
      ...stored,
      input: '{{node.find.outputs}}',
      note: 'mine',
    });
    const [first] = list.data.conditions!.lines;
    expect(
      inputsOf(edited(list, { conditions: { source: '', match: 'all', lines: [first!] } })),
    ).toEqual({ field: 'total', operator: 'gt', value: 1000, note: 'mine' });
  });

  it('edits a condition stored as field, operator and value', () => {
    const step = backendNodeToCanvas(
      node('if', 'erp-condition', { field: 'total', operator: 'gte', value: '500' }),
    );
    expect(step.type).toBe('condition');
    const [line] = step.data.conditions!.lines;
    const raised = { ...line!, value: { from: 'fixed' as const, value: 900 } };
    expect(
      canvasNodeToBackend(
        edited(step, { conditions: { source: '', match: 'all', lines: [raised] } }),
      ).inputs,
    ).toEqual([
      { name: 'field', value: 'total', type: 'string' },
      { name: 'operator', value: 'gte', type: 'string' },
      { name: 'value', value: 900, type: 'string' },
    ]);
  });

  it('refuses an unfinished condition, naming the step', () => {
    const step = {
      ...createWorkflowNode('condition', at, {
        conditions: { source: '', match: 'all', lines: [{ field: 'total', compare: 'gt' }] },
      }),
      id: 'if',
    };
    expect(() => canvasNodeToBackend(step)).toThrow(WorkflowGraphError);
    try {
      canvasNodeToBackend(step);
    } catch (err) {
      expect((err as WorkflowGraphError).nodeId).toBe('if');
    }
    expect(canvasNodeToBackend(createWorkflowNode('condition', at)).inputs).toBeUndefined();
  });

  it('saves run settings and gives a step on its error path an error exit', () => {
    const step = createWorkflowNode('action', at, { onError: 'errorPath', retries: 9 });
    expect(canvasNodeToBackend(step).metadata).toEqual({ retries: '5', onError: 'errorPath' });
    expect(exitsOf('action', step.data)).toEqual({
      plain: true,
      ports: [{ id: 'onError', label: 'If it fails', tone: 'bad' }],
    });
  });

  it('refuses JSON the executor would misread, naming the step', () => {
    const step = createWorkflowNode('action', at, {
      actionType: 'create_invoice',
      params: { data: '{"total":' },
    });
    expect(() => canvasNodeToBackend(step)).toThrow(WorkflowGraphError);
    try {
      canvasNodeToBackend(step);
    } catch (err) {
      expect(err).toMatchObject({
        nodeId: step.id,
        message: '“Fields to fill in” is not valid JSON',
      });
    }
  });

  it('refuses a second start and a delay that is not positive', () => {
    const two = {
      nodes: [createWorkflowNode('trigger', at), createWorkflowNode('trigger', at)],
      edges: [],
    };
    expect(() => canvasGraphToBackend(two)).toThrow('only one start');
    expect(() =>
      canvasNodeToBackend(createWorkflowNode('delay', at, { delayAmount: '0' })),
    ).toThrow('positive');
  });

  it('encodes a new branch with its case ports and labels', () => {
    const step = createWorkflowNode('branch', at, {
      selector: '{{entity.tier}}',
      cases: [
        { id: 'case_1', label: 'Gold', match: 'gold' },
        { id: 'case_3', label: 'Other' },
      ],
    });
    const saved = canvasNodeToBackend(step);
    expect(saved.type).toBe('switch-fork');
    expect(saved.inputs?.map((i) => [i.name, i.value])).toEqual([
      ['value', true],
      ['selector', '{{entity.tier}}'],
      ['cases', 2],
      ['case_1', 'gold'],
      ['case_3', 'Other'],
    ]);
    expect(saved.data).toEqual({
      _studioKind: 'branch',
      cases: [
        { id: 'case_1', label: 'Gold' },
        { id: 'case_3', label: 'Other' },
      ],
    });
    expect(backendNodeToCanvas(saved).data.cases).toEqual([
      { id: 'case_1', label: 'Gold', match: 'gold' },
      { id: 'case_3', label: 'Other', match: 'Other' },
    ]);
  });

  it('refuses a custom schedule without its cron, which the server would run by hand', () => {
    const trigger = createWorkflowNode('trigger', at, { event: 'cron.custom' });
    expect(() => canvasNodeToBackend(trigger)).toThrow(WorkflowGraphError);
    expect(() => canvasNodeToBackend(trigger)).toThrow(/cron schedule/);
    expect(canvasNodeToBackend(edited(trigger, { cron: ' 30 8 * * 1-5 ' })).inputs).toEqual([
      { name: 'scheduleExpression', value: '30 8 * * 1-5', type: 'string' },
    ]);
  });

  it('refuses another ERP event without its name, which the server would run by hand', () => {
    const trigger = createWorkflowNode('trigger', at, { event: '' });
    expect(() => canvasNodeToBackend(trigger)).toThrow(WorkflowGraphError);
    expect(() => canvasNodeToBackend(trigger)).toThrow(/ERP event/);
    expect(canvasNodeToBackend(edited(trigger, { event: ' quotation.accepted ' })).inputs).toEqual([
      { name: 'eventName', value: 'quotation.accepted', type: 'string' },
    ]);
  });

  it('opens a stored event trigger without an event as started by hand, and keeps it as stored', () => {
    const stored = {
      id: 't',
      type: 'receive-erp-event',
      position: at,
      data: { _studioKind: 'trigger' },
    };
    const canvas = backendNodeToCanvas(stored);
    expect(canvas.type).toBe('trigger');
    expect(canvas.data.event).toBe('manual');
    expect(canvasNodeToBackend(canvas)).toEqual(stored);
  });

  it('stores a start by hand as a schedule that never comes', () => {
    const graph = canvasGraphToBackend({
      nodes: [createWorkflowNode('trigger', { x: 0, y: 0 })],
      edges: [],
    });
    expect(graph.nodes).toHaveLength(1);
    expect(graph.nodes[0]).toMatchObject({
      type: 'receive-scheduled-trigger',
      inputs: [{ name: 'scheduleExpression', value: 'manual-execution' }],
      data: { _studioKind: 'trigger' },
    });
    expect(graph.edges).toEqual([]);
  });
});

describe('edges and notes', () => {
  it('keeps named ports as handles and other ports in edge data', () => {
    const graph = backendGraphToCanvas({
      nodes: [
        node('if', 'erp-condition', { cel_expression: 'true' }),
        node('ask', 'workflow-request-approval', { title: 'OK?' }),
        node('mail', 'send-email', { to: 'a@b.c', subject: 's' }),
      ],
      edges: [
        { source: 'if', target: 'ask', sourceOutput: 'true', targetInput: '' },
        { source: 'ask', target: 'mail', sourceOutput: 'approved', targetInput: '' },
        { source: 'mail', target: 'ask', sourceOutput: 'messageId', targetInput: 'body' },
      ],
    });
    expect(graph.edges.map((e) => [e.id, e.sourceHandle, e.data])).toEqual([
      ['if:true->ask:in', 'true', undefined],
      ['ask:approved->mail:in', 'approved', undefined],
      ['mail:messageId->ask:body', null, { sourceOutput: 'messageId', targetInput: 'body' }],
    ]);
    expect(canvasGraphToBackend(graph).edges[2]).toEqual({
      id: 'mail:messageId->ask:body',
      source: 'mail',
      target: 'ask',
      sourceOutput: 'messageId',
      targetInput: 'body',
    });
  });

  it('keeps sticky notes in the view', () => {
    const graph = backendGraphToCanvas({
      nodes: [],
      edges: [],
      view: {
        annotations: [
          { id: 'n1', kind: 'note', position: { x: 4, y: 5 }, text: 'Hi', tone: 'blue' },
        ],
        zoomPref: 2,
      },
    });
    expect(graph.nodes).toEqual([
      {
        id: 'n1',
        type: 'note',
        position: { x: 4, y: 5 },
        data: { title: '', text: 'Hi', tone: 'blue' },
      },
    ]);
    expect(canvasGraphToBackend(graph).view).toEqual({
      zoomPref: 2,
      annotations: [{ id: 'n1', kind: 'note', position: { x: 4, y: 5 }, text: 'Hi', tone: 'blue' }],
    });
    expect(canvasGraphToBackend({ ...graph, nodes: [] }).view?.['annotations']).toEqual([]);
  });

  it('only lets a connection through when the flow stays a valid DAG', () => {
    const trigger = createWorkflowNode('trigger', at);
    const check = createWorkflowNode('condition', at);
    const wait = createWorkflowNode('delay', at);
    const out = createWorkflowNode('output', at);
    const nodes = [trigger, check, wait, out];
    const edges = [
      { id: 'a', source: trigger.id, target: check.id },
      { id: 'b', source: check.id, target: wait.id, sourceHandle: 'true' },
    ];
    const reject = (source: string, target: string, sourceHandle: string | null = null) =>
      connectionRejection({ source, target, sourceHandle }, nodes, edges);
    expect(reject(check.id, check.id)).toMatch(/itself/);
    expect(reject(check.id, trigger.id, 'false')).toMatch(/before the start/);
    expect(reject(out.id, check.id)).toMatch(/ends the run/);
    expect(reject(check.id, out.id, 'true')).toMatch(/already/);
    expect(reject(wait.id, check.id)).toMatch(/loop/);
    expect(reject(check.id, out.id, 'false')).toBeNull();
  });
});
