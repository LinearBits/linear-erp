// @vitest-environment happy-dom
import { useState } from 'react';
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { ToastContext } from '@linearbits/shared/ui/toast';
import {
  ANSWER_ALLOWED,
  ANSWER_MESSAGE,
  ANSWER_ROLE,
  vocabulary,
  type RuleVocabulary,
} from '../lib/ruleFields';
import { DecisionTableEditor } from './DecisionTableEditor';
import type { DecisionTableDoc } from './model';
import { tableProblems, type TableProblem } from './problems';

vi.mock('@erp/hooks/useRefLabels', async (importOriginal) => ({
  ...(await importOriginal<object>()),
  useRefLabels: () => new Map(),
}));

const HOOK: RuleVocabulary = vocabulary(
  [
    {
      name: '',
      label: 'Sales order',
      fields: [
        { path: 'total', label: 'Total', kind: 'number' },
        {
          path: 'status',
          label: 'Status',
          kind: 'text',
          options: [
            { value: 'draft', label: 'Draft' },
            { value: 'confirmed', label: 'Confirmed' },
          ],
        },
        { path: 'note', label: 'Note', kind: 'text' },
        { path: 'due_date', label: 'Due date', kind: 'date' },
        { path: 'is_paid', label: 'Paid', kind: 'yes_no' },
      ],
    },
    {
      name: 'customer',
      label: 'Customer',
      fields: [{ path: 'customer.credit_limit', label: 'Credit limit', kind: 'number' }],
    },
    {
      name: 'user',
      label: 'Who makes the change',
      fields: [{ path: 'user.role', label: 'Role', kind: 'role' }],
    },
  ],
  [
    { path: ANSWER_ALLOWED, label: 'Allowed', kind: 'yes_no' },
    { path: ANSWER_MESSAGE, label: 'Message', kind: 'text' },
    { path: ANSWER_ROLE, label: 'Role', kind: 'roles' },
    { path: 'set.note', label: 'Note', kind: 'text' },
  ],
  { hook: true },
);

const ROLES = [
  { value: 'manager', label: 'Manager' },
  { value: 'cashier', label: 'Cashier' },
];

const LIMIT: DecisionTableDoc = {
  hitPolicy: 'first',
  inputs: ['total'],
  outputs: [ANSWER_ALLOWED, ANSWER_MESSAGE],
  rules: [
    {
      id: 'a',
      when: { total: { op: '>', value: '1000' } },
      then: { allowed: 'false', message: 'Too much' },
    },
    { id: 'b', when: { total: { op: 'any', value: '' } }, then: { allowed: 'true', message: '' } },
  ],
};

function edit(
  start: DecisionTableDoc,
  props: Partial<Parameters<typeof DecisionTableEditor>[0]> = {},
) {
  const seen = { doc: start };
  const onJsonPending = vi.fn();
  const Host = () => {
    const [doc, setDoc] = useState(start);
    seen.doc = doc;
    return (
      <DecisionTableEditor
        name="Limit"
        doc={doc}
        words={HOOK}
        roles={ROLES}
        onChange={setDoc}
        onJsonPending={onJsonPending}
        {...props}
      />
    );
  };
  render(<Host />);
  return { seen, onJsonPending };
}

const change = (name: string, value: string) =>
  fireEvent.change(screen.getByLabelText(name), { target: { value } });
const click = (name: string | RegExp) => fireEvent.click(screen.getByRole('button', { name }));

afterEach(cleanup);

describe('the grid of a rule', () => {
  it('adds a column by its label and a cell that offers what the field holds', () => {
    const { seen } = edit(LIMIT);
    click('Add a condition');
    const sheet = screen.getByRole('dialog', { name: 'What should the rule look at?' });
    expect(within(sheet).getByRole('region', { name: 'Customer' })).toBeTruthy();
    fireEvent.click(within(sheet).getByRole('button', { name: /^Status/ }));
    expect(seen.doc.inputs).toEqual(['total', 'status']);

    change('Row 1 Status operator', '==');
    const value = screen.getByLabelText<HTMLSelectElement>('Row 1 Status value');
    expect([...value.options].map((option) => option.textContent)).toEqual([
      'Choose…',
      'Draft',
      'Confirmed',
    ]);
    change('Row 1 Status value', 'draft');
    expect(seen.doc.rules[0]?.when['status']).toEqual({ op: '==', value: 'draft' });
  });

  it('gives text its quotation marks by itself', () => {
    const { seen } = edit({
      ...LIMIT,
      inputs: ['note'],
      rules: [{ id: 'a', when: { note: { op: '==', value: '' } }, then: {} }],
    });
    change('Row 1 Note value', '15');
    expect(seen.doc.rules[0]?.when['note']).toEqual({ op: '==', value: '"15"' });
    expect(screen.getByLabelText<HTMLInputElement>('Row 1 Note value').value).toBe('15');
    change('Row 1 output Message when refused', 'true');
    expect(seen.doc.rules[0]?.then['message']).toBe('"true"');
  });

  it('writes yes and no, days from today, a role and another field in words', () => {
    const { seen } = edit({
      ...LIMIT,
      inputs: ['is_paid', 'due_date', 'user.role', 'total'],
      rules: [{ id: 'a', when: {}, then: {} }],
    });
    change('Row 1 Paid operator', 'no');
    change('Row 1 Due date operator', 'before');
    change('Row 1 Due date value: which day', 'ago');
    change('Row 1 Due date value: number of days', '30');
    change('Row 1 Who makes the change: Role operator', '!=');
    change('Row 1 Who makes the change: Role value', 'manager');
    change('Row 1 Total operator', 'field:>');
    change('Row 1 Total value', 'customer.credit_limit');
    expect(seen.doc.rules[0]?.when).toEqual({
      is_paid: { op: '!=', value: 'true' },
      due_date: { op: 'before', value: 'today-30' },
      'user.role': { op: '!=', value: 'manager' },
      total: { op: '>', value: '=customer.credit_limit' },
    });
  });

  it('says at the cell what keeps it from being saved', () => {
    edit({
      ...LIMIT,
      rules: [{ id: 'a', when: { total: { op: '>', value: 'lots' } }, then: { allowed: 'false' } }],
    });
    const value = screen.getByLabelText('Row 1 Total value');
    expect(value.getAttribute('aria-invalid')).toBe('true');
    const said = document.getElementById(value.getAttribute('aria-describedby') ?? '');
    expect(said?.textContent).toMatch(/not a number/);
  });

  it('shows what the server found at its cell, and moves to it', async () => {
    const found: TableProblem = {
      row: 2,
      side: 'output',
      field: ANSWER_MESSAGE,
      message: 'The message is never shown.',
      severity: 'warning',
    };
    const onArrived = vi.fn();
    edit(LIMIT, { problems: [found], goTo: found, onArrived });
    const message = screen.getByLabelText('Row 2 output Message when refused');
    const said = document.getElementById(message.getAttribute('aria-describedby') ?? '');
    expect(said?.textContent).toBe('The message is never shown.');
    await waitFor(() => expect(onArrived).toHaveBeenCalled());
    expect(message.closest('td')?.contains(document.activeElement)).toBe(true);
  });

  it('adds what a rule may answer in plain words', () => {
    const { seen } = edit({ ...LIMIT, outputs: [], rules: [{ id: 'a', when: {}, then: {} }] });
    click('Add an answer');
    click('Refuse with this message');
    expect(seen.doc.outputs).toEqual([ANSWER_ALLOWED, ANSWER_MESSAGE]);
    click('Add an answer');
    expect(screen.queryByRole('button', { name: 'Refuse with this message' })).toBeNull();
    click('Ask for a role');
    fireEvent.change(screen.getByLabelText('Row 1 output Ask for a role: add'), {
      target: { value: 'manager' },
    });
    expect(seen.doc.rules[0]?.then[ANSWER_ROLE]).toBe('manager');
    click('Add an answer');
    click('Fill in a field…');
    const sheet = screen.getByRole('dialog', { name: 'Which field should the rule fill in?' });
    fireEvent.click(within(sheet).getByRole('button', { name: /^Note/ }));
    expect(seen.doc.outputs.at(-1)).toBe('set.note');
    expect(screen.getByRole('columnheader', { name: /Fill in Note/ })).toBeTruthy();
  });

  it('asks before a column goes with what it says, and brings a deleted row back', () => {
    const { seen } = edit({ ...LIMIT, inputs: ['total', 'status'] });
    click('Remove the column Status');
    expect(seen.doc.inputs).toEqual(['total']);
    click('Remove the column Message when refused');
    expect(seen.doc.outputs).toHaveLength(2);
    const ask = screen.getByRole('alertdialog');
    expect(ask.textContent).toContain('What 1 row says in this column goes with it.');
    fireEvent.click(within(ask).getByRole('button', { name: 'Remove the column' }));
    expect(seen.doc.outputs).toEqual([ANSWER_ALLOWED]);

    click('Delete row 1');
    expect(seen.doc.rules.map((row) => row.id)).toEqual(['b']);
    click('Undo');
    expect(seen.doc.rules.map((row) => row.id)).toEqual(['a', 'b']);
  });

  it('says what to do when the last row is gone', () => {
    const { seen } = edit({ ...LIMIT, rules: LIMIT.rules.slice(0, 1) });
    click('Delete row 1');
    expect(screen.getByText('No rows yet')).toBeTruthy();
    click('Add the first row');
    expect(seen.doc.rules).toHaveLength(1);
    expect(screen.queryByText('No rows yet')).toBeNull();
    expect(screen.getByRole('button', { name: 'Delete row 1' })).toBeTruthy();
  });

  it('keeps the focus on a row that moves', () => {
    const { seen } = edit({
      ...LIMIT,
      rules: [...LIMIT.rules, { id: 'c', when: {}, then: { allowed: 'true' } }],
    });
    act(() => screen.getByRole('button', { name: 'Move row 1 down' }).focus());
    click('Move row 1 down');
    expect(seen.doc.rules.map((row) => row.id)).toEqual(['b', 'a', 'c']);
    expect(document.activeElement?.getAttribute('aria-label')).toBe('Move row 2 down');
  });
});

describe('beside the grid', () => {
  it('reads the rule out in words and marks the row that decided', () => {
    edit(LIMIT, { matched: new Set(['a']) });
    const rows = within(screen.getByRole('list', { name: 'The rule in words' })).getAllByRole(
      'listitem',
    );
    expect(rows[0]?.textContent).toContain(
      'If Total is more than 1,000: refuse it with “Too much”',
    );
    expect(rows[0]?.textContent).toContain('Decided');
    expect(rows[1]?.textContent).toContain('In every other case: allow it');
  });

  it('takes a document typed by hand only once it is used', () => {
    const { seen, onJsonPending } = edit(LIMIT);
    const box = screen.getByLabelText<HTMLTextAreaElement>(/^Stored document/);
    fireEvent.change(box, { target: { value: '{' } });
    expect(onJsonPending).toHaveBeenLastCalledWith(true);
    click('Use this document');
    expect(screen.getByText(/This is not JSON/)).toBeTruthy();
    expect(seen.doc).toBe(LIMIT);
    click('Discard what I typed');
    expect(onJsonPending).toHaveBeenLastCalledWith(false);

    fireEvent.change(box, { target: { value: box.value.replace('> 1000', '> 2000') } });
    click('Use this document');
    expect(seen.doc.rules[0]?.when['total']).toEqual({ op: '>', value: '2000' });
    expect(onJsonPending).toHaveBeenLastCalledWith(false);
  });
});

describe('what keeps a table from being saved', () => {
  it('names a field not chosen and a number of days not typed', () => {
    const doc: DecisionTableDoc = {
      ...LIMIT,
      outputs: [ANSWER_ALLOWED, 'set.due_date'],
      rules: [
        {
          id: 'a',
          when: {},
          then: { allowed: '=', 'set.due_date': '=d(now.date).add(, "d").format("%Y-%m-%d")' },
        },
      ],
    };
    expect(tableProblems(doc, HOOK).map((problem) => problem.message)).toEqual([
      'Choose the field to take it from.',
      'Type the number of days.',
    ]);
  });

  it('puts a ready table in the grid and takes it back with Undo', () => {
    const push = vi.fn();
    const seen = { doc: LIMIT, name: 'Limit' };
    const onJsonPending = vi.fn();
    const Host = () => {
      const [doc, setDoc] = useState(LIMIT);
      const [name, setName] = useState('Limit');
      seen.doc = doc;
      seen.name = name;
      return (
        <ToastContext.Provider value={{ push }}>
          <DecisionTableEditor
            name={name}
            doc={doc}
            words={HOOK}
            roles={ROLES}
            onNameChange={setName}
            onChange={setDoc}
            onJsonPending={onJsonPending}
          />
        </ToastContext.Provider>
      );
    };
    render(<Host />);
    fireEvent.click(screen.getByRole('button', { name: 'Ready tables' }));
    const sheet = screen.getByRole('dialog', { name: 'Ready decision tables' });
    fireEvent.click(within(sheet).getByRole('button', { name: /^Delivery fee by distance/ }));
    expect(screen.queryByRole('dialog')).toBeNull();
    expect(seen.doc.inputs).toEqual(['order_total', 'distance_km']);
    // The table keeps the name it was given.
    expect(seen.name).toBe('Limit');
    const undo = push.mock.lastCall?.[2] as { readonly onClick: () => void };
    act(() => undo.onClick());
    expect(seen.doc).toEqual(LIMIT);
  });

  it('keeps the table in the grid as a template of your own', () => {
    edit(LIMIT);
    fireEvent.click(screen.getByRole('button', { name: 'Save as template' }));
    const dialog = screen.getByRole('dialog', { name: 'Save as template' });
    fireEvent.change(within(dialog).getByRole('textbox'), { target: { value: 'Small fees' } });
    fireEvent.click(within(dialog).getByRole('button', { name: /Save/ }));
    expect(screen.queryByRole('dialog')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Ready tables' }));
    expect(screen.getByRole('button', { name: /^Small fees/ })).toBeTruthy();
  });
});
