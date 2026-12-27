import { describe, expect, it } from 'vitest';
import {
  readableText,
  startsWith,
  templateEffects,
  templateNeeds,
  templateOutline,
} from './templateOutline';
import { fillSettingText, settingProblem, settingVariables } from './templateSettings';
import { parseTemplate, type WorkflowTemplate } from './templates';

const at = { x: 0, y: 0 };
const input = (name: string, value: unknown) => ({ name, value, type: 'string' });

function template(extra: Record<string, unknown> = {}): WorkflowTemplate {
  const parsed = parseTemplate({
    id: 'erp-large-order',
    name: 'Large order check',
    description: 'When an order is 500 or more, ask a supervisor.',
    builtin: true,
    tags: ['erp', 'sales'],
    trigger: 'manual',
    settings: [
      { key: 'limit', label: 'Limit', kind: 'amount', default: '500', min: 0, max: 1e9 },
      { key: 'wait', label: 'Days', kind: 'days', default: '3', min: 1, max: 365 },
      { key: 'approver', label: 'Who decides', kind: 'role', default: 'supervisor' },
      { key: 'mystery', label: 'Unknown', kind: 'colour', default: 'red' },
    ],
    settingTexts: {
      description: 'When an order is [[limit]] or more, ask [[approver]].',
      steps: { large: '[[limit]] or more?', wait: 'Wait [[wait]]' },
      roles: { ask: 'approver' },
    },
    nodes: [
      {
        id: 'hold',
        type: 'erp-create-task',
        name: 'Hold task',
        position: at,
        inputs: [input('title', 'Hold {{entity.order_number}}'), input('priority', 'urgent')],
      },
      {
        id: 'start',
        type: 'receive-erp-event',
        name: 'When an order is confirmed',
        position: at,
        inputs: [input('eventName', 'sales_order.confirmed')],
      },
      {
        id: 'large',
        type: 'erp-condition',
        name: '500 or more?',
        position: at,
        inputs: [input('cel_expression', 'total >= 500')],
      },
      {
        id: 'ask',
        type: 'workflow-request-approval',
        name: 'Ask about the order',
        position: at,
        inputs: [
          input('approverType', 'role'),
          input('approverRole', 'supervisor'),
          input('title', 'Ship {{entity.order_number}}?'),
        ],
      },
      {
        id: 'wait',
        type: 'workflow-delay',
        name: 'Wait 3 days',
        position: at,
        inputs: [{ name: 'delayMs', value: 259_200_000, type: 'number' }],
      },
      {
        id: 'tell',
        type: 'erp-send-notification',
        name: 'Tell the managers',
        position: at,
        inputs: [input('title', 'Shipped'), input('message', 'Done'), input('role', 'manager')],
      },
    ],
    edges: [
      { source: 'start', target: 'large' },
      { source: 'large', target: 'ask', sourceOutput: 'true' },
      { source: 'ask', target: 'wait', sourceOutput: 'approved' },
      { source: 'wait', target: 'tell' },
      { source: 'ask', target: 'hold', sourceOutput: 'rejected' },
    ],
    ...extra,
  });
  if (!parsed) throw new Error('no template');
  return parsed;
}

describe('templateOutline', () => {
  it('lists the steps in the order they run, under the answer that leads to each', () => {
    expect(
      templateOutline(template()).map((line) => [line.depth, line.lead, line.title, line.detail]),
    ).toEqual([
      [0, '', 'When an order is confirmed', ''],
      [0, '', '500 or more?', ''],
      [1, 'If yes', 'Ask about the order', 'Asks a supervisor: “Ship [order number]?”'],
      [2, 'If approved', 'Wait 3 days', ''],
      [2, '', 'Tell the managers', 'To the managers: “Shipped”'],
      [2, 'If rejected', 'Hold task', 'Task: “Hold [order number]” (urgent priority)'],
    ]);
  });

  it('follows the values being filled in, and the default while one cannot be used', () => {
    const lines = templateOutline(template(), {
      limit: '12500',
      wait: '0',
      approver: 'company_admin',
    });
    expect(lines[1]?.title).toBe('12,500 or more?');
    expect(lines[2]?.detail).toContain('Asks a company admin');
    expect(lines[3]?.title).toBe('Wait 3 days');
  });

  it('lists a step two paths share once, and a step nothing leads to', () => {
    const lines = templateOutline(
      template({
        edges: [
          { source: 'start', target: 'large' },
          { source: 'large', target: 'tell', sourceOutput: 'true' },
          { source: 'large', target: 'tell', sourceOutput: 'false' },
        ],
      }),
    );
    expect(lines.filter((line) => line.step.id === 'tell')).toHaveLength(1);
    expect(lines).toHaveLength(6);
  });

  it('says what starts it, what it needs and what a run can leave behind', () => {
    expect(startsWith(template())).toBe('When an order is confirmed');
    expect(templateNeeds(template(), { approver: 'manager' })).toEqual([
      'At least one person who can decide: a manager',
      'People to notify: the managers',
    ]);
    expect(templateEffects(template())).toEqual([
      'Asks for up to 1 approval',
      'Opens up to 1 task',
      'Sends up to 1 notification',
      'Changes no other record',
    ]);
  });

  it('reads variables as the words people know', () => {
    expect(readableText('Dear {{entity.customer_name}},\n\nHi')).toBe('Dear [customer name], Hi');
    expect(readableText('{{node.find.outputs.items[0].name}} {{ upper(entity.name) }}')).toBe(
      '[name] […]',
    );
  });
});

describe('template settings', () => {
  const { settings } = template();

  it('asks for the kinds it knows, with the default filled in', () => {
    expect(
      settingVariables(settings).map((item) => [item.key, item.type, item.defaultValue]),
    ).toEqual([
      ['limit', 'number', '500'],
      ['wait', 'number', '3'],
      ['approver', 'choice', 'supervisor'],
    ]);
  });

  it('offers ready answers the setting takes', () => {
    const [limit, wait, approver] = settingVariables(settings);
    expect(limit?.options?.map((option) => option.label)).toEqual([
      '250',
      '500',
      '1,000',
      '2,500',
      '5,000',
    ]);
    expect(wait?.options?.[0]).toEqual({ value: '1', label: '1 day' });
    expect(approver?.options?.map((option) => option.value)).toEqual([
      'supervisor',
      'manager',
      'company_admin',
    ]);
  });

  it('refuses what the server would refuse', () => {
    const [limit, wait, approver] = settings;
    if (!limit || !wait || !approver) throw new Error('settings');
    expect(settingProblem(limit, '250.50')).toBeNull();
    expect(settingProblem(limit, '')).toBe('Enter a number');
    expect(settingProblem(limit, '-1')).toBe('Enter 0 or more');
    expect(settingProblem(wait, '1.5')).toBe('Enter a whole number');
    expect(settingProblem(wait, '400')).toBe('Enter a number from 1 to 365');
    expect(settingProblem(approver, 'cashier')).toBe('Pick one of the roles');
  });

  it('writes values the way a sentence needs them', () => {
    expect(fillSettingText('After [[wait]]: [[limit]], [[gone]]', settings, { wait: '1' })).toBe(
      'After 1 day: 500, [[gone]]',
    );
  });
});
