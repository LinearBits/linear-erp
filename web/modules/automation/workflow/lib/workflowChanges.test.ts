import { describe, expect, it } from 'vitest';
import {
  namedBySteps,
  openVersion,
  workflowChanges,
  type StepNames,
  type WorkflowVersion,
} from './workflowChanges';

type Input = readonly [name: string, value: unknown];

const node = (id: string, type: string, name: string, inputs: readonly Input[] = []) => ({
  id,
  type,
  name,
  position: { x: 0, y: 0 },
  inputs: inputs.map(([key, value]) => ({ name: key, value, type: 'string' })),
});
const edge = (source: string, target: string, sourceOutput = '') => ({
  id: `${source}-${target}`,
  source,
  target,
  sourceOutput,
});

const START = node('start', 'receive-erp-event', 'Start', [['eventName', 'invoice.overdue']]);
const large = (limit: number) =>
  node('large', 'erp-condition', 'Is it large?', [
    ['field', 'balance_due'],
    ['operator', 'gt'],
    ['value', limit],
  ]);
const tell = (inputs: readonly Input[]) =>
  node('tell', 'erp-send-notification', 'Tell the office', [
    ['title', 'Invoice {{entity.name}} is late'],
    ['message', 'Please call'],
    ...inputs,
  ]);
const version = (
  nodes: readonly unknown[],
  edges: readonly unknown[],
  name = 'Chase invoices',
): WorkflowVersion => openVersion({ name, description: '', nodes, edges })!;

const NO_NAMES: StepNames = new Map();
const lines = (before: WorkflowVersion | null, after: WorkflowVersion, names = NO_NAMES) =>
  workflowChanges(before, after, names).map(({ kind, step, setting, before: was, after: is }) =>
    [kind, [step, setting].filter(Boolean).join(' · '), was, is].filter(
      (part) => part !== undefined,
    ),
  );

const WIRES = [edge('start', 'large'), edge('large', 'tell', 'true')];
const RUNNING = version([START, large(600), tell([['role', 'manager']])], WIRES);

describe('what a version of a workflow changes', () => {
  it('says nothing about where a step stands on the canvas', () => {
    const moved = version(
      [START, { ...large(600), position: { x: 500, y: 90 } }, tell([['role', 'manager']])],
      WIRES,
    );
    expect(lines(RUNNING, moved)).toEqual([]);
  });

  it('says a changed limit, receiver and text as people read them', () => {
    const after = version(
      [
        START,
        large(700),
        node('tell', 'erp-send-notification', 'Tell the office', [
          ['title', 'Invoice {{entity.name}} is very late'],
          ['message', 'Please call'],
          ['role', 'company_admin'],
        ]),
      ],
      WIRES,
      'Chase large invoices',
    );
    expect(lines(RUNNING, after)).toEqual([
      ['changed', 'The workflow · Name', 'Chase invoices', 'Chase large invoices'],
      [
        'changed',
        'Is it large? · Asks',
        'Balance due is more than 600',
        'Balance due is more than 700',
      ],
      [
        'changed',
        'Tell the office · Title',
        'Invoice ‹Name or number› is late',
        'Invoice ‹Name or number› is very late',
      ],
      ['changed', 'Tell the office · Or to everyone with the role', 'Manager', 'Admin'],
    ]);
  });

  it('lists new and removed steps whole, and where the steps around them lead now', () => {
    const wait = node('wait', 'workflow-delay', 'Give them a day', [['delayMs', 86_400_000]]);
    const after = version(
      [START, large(600), wait, tell([['role', 'manager']])],
      [edge('start', 'large'), edge('large', 'wait', 'true'), edge('wait', 'tell')],
    );
    expect(lines(RUNNING, after)).toEqual([
      ['changed', 'Is it large? · “Yes” leads to', 'Tell the office', 'Give them a day'],
      ['added', 'Give them a day', 'Delay\nWaits: 1 day'],
    ]);
    expect(lines(after, RUNNING)).toEqual([
      ['changed', 'Is it large? · “Yes” leads to', 'Give them a day', 'Tell the office'],
      ['removed', 'Give them a day', 'Delay\nWaits: 1 day'],
    ]);
  });

  it('names the person a step is about, and tells two apart whose names are not known', () => {
    const [sara, omar] = [
      '0b9e8a52-1111-4a6b-9d7e-1f2a3b4c5d6e',
      '0b9e8a52-2222-4a6b-9d7e-1f2a3b4c5d6e',
    ];
    const before = version([START, tell([['userId', sara]])], [edge('start', 'tell')]);
    const after = version([START, tell([['userId', omar]])], [edge('start', 'tell')]);
    expect(namedBySteps(after)).toEqual([{ entity: 'User', id: omar }]);
    const names = new Map([
      [sara!, 'Sara'],
      [omar!, 'Omar'],
    ]);
    expect(lines(before, after, names)).toEqual([
      ['changed', 'Tell the office · Send to', 'Sara', 'Omar'],
    ]);
    expect(lines(before, after)).toEqual([['changed', 'Tell the office · Send to', sara, omar]]);
  });

  it('shows what is stored where two texts read the same', () => {
    const text = (path: string) =>
      version(
        [START, tell([['actionUrl', `/open?id={{call(entity.${path})}}`]])],
        [edge('start', 'tell')],
      );
    expect(lines(text('id'), text('number'))).toEqual([
      [
        'changed',
        'Tell the office · Opens another page',
        '/open?id={{call(entity.id)}}',
        '/open?id={{call(entity.number)}}',
      ],
    ]);
  });

  it('says all of a step that does something else now as one change', () => {
    const after = version(
      [
        START,
        large(600),
        node('tell', 'erp-create-task', 'Tell the office', [
          ['title', 'Call the customer'],
          ['priority', 'high'],
        ]),
      ],
      WIRES,
    );
    expect(lines(RUNNING, after)).toEqual([
      [
        'changed',
        'Tell the office · What it does',
        'Send in-app notification\nTitle: Invoice ‹Name or number› is late\nMessage: Please call\nOr to everyone with the role: Manager',
        'Create task\nTitle: Call the customer\nPriority: High',
      ],
    ]);
  });

  it('is the whole workflow, in the order a run takes, where nothing runs yet', () => {
    const first = version([tell([['role', 'manager']]), large(600), START], WIRES);
    expect(lines(null, first).map(([kind, step]) => [kind, step])).toEqual([
      ['added', 'Start'],
      ['added', 'Is it large?'],
      ['added', 'Tell the office'],
    ]);
    expect(lines(null, first)[0]).toEqual([
      'added',
      'Start',
      'Starts: Every day while an invoice is overdue',
    ]);
  });

  it('cannot open a version with a step of no type', () => {
    expect(openVersion({ nodes: [{ id: 'x' }], edges: [] })).toBeNull();
    expect(openVersion(undefined)).toBeNull();
  });
});
