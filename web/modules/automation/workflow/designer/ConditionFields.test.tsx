// @vitest-environment happy-dom
import { cleanup, fireEvent, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import {
  choose,
  offered,
  openStep,
  ORDER_CREATED,
  optionsOf,
  reload,
  serve,
  set,
  step,
} from './stepEditor.testkit';
import { canvasGraphToBackend } from '../lib/graph';
import type { WorkflowNodeData } from '../lib/types';

beforeEach(() => serve());
afterEach(cleanup);

const FIELD = 'Field of condition 1';
const COMPARISON = 'Comparison of condition 1';
const VALUE = 'Value of condition 1';
const SOURCE = `Where “${VALUE}” comes from`;
const press = (name: string) => fireEvent.click(screen.getByRole('button', { name }));

/** What the server gets for the condition as it stands. */
const stored = (data: WorkflowNodeData) => {
  const { nodes } = canvasGraphToBackend({ nodes: [step('if', 'condition', data)], edges: [] });
  return Object.fromEntries((nodes[0]?.inputs ?? []).map(({ name, value }) => [name, value]));
};

describe('ConditionFields', () => {
  it('asks for a field by name, how to compare it, and one of its own values', () => {
    const { current } = openStep(step('if', 'condition', {}));
    expect(offered(FIELD)).toEqual([
      'Order number',
      'Status',
      'Total',
      'Deposit',
      'Due date',
      'Paid',
      'Customer',
      'Region',
    ]);
    choose(FIELD, 'Status');
    expect(optionsOf(COMPARISON)).toEqual(['is', 'is not', 'is filled in', 'is empty']);
    expect(optionsOf(VALUE)).toEqual(['Choose', 'Draft', 'Confirmed', 'On hold']);
    set(VALUE, 'on_hold');
    expect(screen.getByText('Takes the Yes exit when Status is On hold.')).toBeTruthy();
    expect(stored(current())).toEqual({ field: 'status', operator: 'equals', value: 'on_hold' });
  });

  it('compares a number as one, also with another number of the record', () => {
    const { current } = openStep(step('if', 'condition', {}));
    choose(FIELD, 'Total');
    set(COMPARISON, 'gt');
    set(VALUE, 'a lot');
    expect(screen.getByText('Enter a number')).toBeTruthy();
    set(VALUE, '1000');
    expect(stored(current())).toEqual({ field: 'total', operator: 'gt', value: 1000 });
    set(SOURCE, 'field');
    expect(offered(VALUE)).toEqual(['Total', 'Deposit']);
    choose(VALUE, 'Deposit');
    expect(screen.getByText('Takes the Yes exit when Total is more than Deposit.')).toBeTruthy();
    expect(stored(current())['value']).toBe('{{entity.deposit}}');
  });

  it('counts from today for a date, and picks a record by name', () => {
    const { current } = openStep(step('if', 'condition', {}));
    choose(FIELD, 'Due date');
    expect(optionsOf(COMPARISON)).toContain('is before');
    set(COMPARISON, 'lt');
    set(SOURCE, 'days');
    set('Days from today', '-7');
    expect(current().conditions?.lines[0]?.value).toEqual({ from: 'today', days: -7 });
    choose(FIELD, 'Customer');
    set(`${VALUE}: Customer`, 'c-1');
    expect(stored(current())).toMatchObject({ field: 'customer_id', value: 'c-1' });
  });

  it('joins several conditions, all or any of them', () => {
    const { current } = openStep(step('if', 'condition', {}));
    choose(FIELD, 'Paid');
    // Paid is or is not: there is nothing to choose between.
    expect(screen.queryByRole('combobox', { name: COMPARISON })).toBeNull();
    set(VALUE, 'true');
    press('Add a condition');
    choose('Field of condition 2', 'Region');
    set('Value of condition 2', 'Cairo');
    fireEvent.click(screen.getByRole('button', { name: 'Any of these' }));
    expect(
      screen.getByText('Takes the Yes exit when Paid is Yes or Region is Cairo.'),
    ).toBeTruthy();
    expect(stored(current())).toEqual({
      cel_expression:
        'is_paid == true || (has(custom_fields.region) && custom_fields.region == "Cairo")',
    });
    press('Remove condition 2');
    expect(stored(current())).toMatchObject({ field: 'is_paid', value: true });
  });

  it('keeps the keyboard in the list when lines come and go', async () => {
    openStep(step('if', 'condition', {}));
    choose(FIELD, 'Paid');
    press('Add a condition');
    const second = screen.getByRole('combobox', { name: 'Field of condition 2' });
    expect(document.activeElement).toBe(second);
    expect(screen.getByRole('listbox', { name: 'Field of condition 2' })).toBeTruthy();
    const remove = screen.getByRole('button', { name: 'Remove condition 2' });
    remove.focus();
    fireEvent.click(remove);
    await waitFor(() =>
      expect(document.activeElement).toBe(
        screen.getByRole('button', { name: 'Remove condition 1' }),
      ),
    );
    const asText = screen.getByRole('button', { name: 'Write it as text' });
    asText.focus();
    fireEvent.click(asText);
    await waitFor(() =>
      expect(document.activeElement).toBe(screen.getByLabelText('Condition as text')),
    );
  });

  it('forgets where the value came from when another kind of field is chosen', () => {
    openStep(step('if', 'condition', {}));
    choose(FIELD, 'Due date');
    set(SOURCE, 'days');
    choose(FIELD, 'Customer');
    expect(screen.queryByLabelText('Days from today')).toBeNull();
    expect(screen.getByLabelText(SOURCE)).toHaveProperty('value', 'fixed');
  });

  it('can look at what an earlier step answered', () => {
    const { current } = openStep(step('if', 'condition', {}), {
      before: [
        step('start', 'trigger', { event: 'manual' }),
        step('find', 'action', {
          title: 'Find the customer',
          actionType: 'find_record',
          params: { entityType: 'Customer', entityId: 'c-1' },
        }),
      ],
    });
    expect(screen.getByLabelText('Look at')).toHaveProperty('value', 'find');
    expect(offered(FIELD)).toContain('Credit limit');
    choose(FIELD, 'Credit limit');
    set(VALUE, '500');
    expect(stored(current())).toEqual({
      field: 'record.credit_limit',
      operator: 'equals',
      value: 500,
      input: '{{node["find"].outputs}}',
    });
  });

  it('goes to text and back without losing the condition', () => {
    const { current } = openStep(step('if', 'condition', {}));
    choose(FIELD, 'Total');
    set(COMPARISON, 'gte');
    set(VALUE, '1000');
    press('Write it as text');
    expect(screen.getByLabelText('Condition as text')).toHaveProperty(
      'value',
      'total != null && total >= 1000',
    );
    press('Show as a list');
    expect(screen.getByText('Takes the Yes exit when Total is at least 1,000.')).toBeTruthy();
    expect(current().expression).toBeUndefined();
  });

  it('says what the names stand for when a condition reads two records, also as text', () => {
    const { current } = openStep(step('if', 'condition', {}), {
      before: [
        ORDER_CREATED,
        step('find', 'action', {
          title: 'Find the customer',
          actionType: 'find_record',
          params: { entityType: 'Customer', entityId: '{{entity.customer_id}}' },
        }),
      ],
    });
    choose(FIELD, 'Total');
    set(COMPARISON, 'gt');
    set(SOURCE, 'field');
    choose(VALUE, /^Credit limit/);
    press('Add a condition');
    choose('Field of condition 2', 'Paid');
    set('Value of condition 2', 'false');
    const asList = stored(current());
    press('Write it as text');
    expect(stored(current())).toEqual(asList);
    const names = () => screen.getByLabelText('What the names stand for').textContent;
    expect(names()).toContain('totalTotal');
    expect(names()).toContain('Credit limit (Find the customer)');
    const text = screen.getByLabelText<HTMLTextAreaElement>('Condition as text');
    fireEvent.change(text, { target: { value: `${text.value} && deposit > 10` } });
    // A field somebody adds is read from the record too.
    expect(names()).toContain('depositDeposit');
    expect(stored(current())['input']).toMatchObject({ deposit: '{{entity.deposit}}' });
    press('Show as a list');
    expect(screen.getAllByRole('combobox', { name: /^Field of condition/ })).toHaveLength(3);
  });

  it('keeps what a list cannot say as text, with the fields at hand', () => {
    const { current } = openStep(step('if', 'condition', { expression: 'total * 0.1 > deposit ' }));
    expect(
      screen.getByText('This condition says more than the list can show, so it stays text.'),
    ).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Show as a list' })).toBeNull();
    press('Insert a field into Condition as text');
    choose('Field to insert into Condition as text', /^Status/);
    expect(current().expression).toBe('total * 0.1 > deposit status');
  });

  it('says why the fields are not listed, and how to get them', () => {
    serve({ 'workflow:record-fields:SalesOrder': { error: 'Offline' } });
    openStep(step('if', 'condition', {}));
    expect(screen.getByText(/Could not load the fields of the record/)).toBeTruthy();
    press('Try again');
    expect(reload).toHaveBeenCalledWith('workflow:record-fields:SalesOrder');
    cleanup();
    openStep(step('if', 'condition', {}), {
      before: [step('start', 'trigger', { event: 'manual' })],
    });
    expect(screen.getByText(/This workflow starts without a record/)).toBeTruthy();
  });

  it('reads the record somebody starts the workflow for', () => {
    const { current } = openStep(
      step('if', 'condition', { expression: 'total * 0.1 > deposit ' }),
      {
        before: [step('start', 'trigger', { event: 'manual' })],
        startedFor: 'SalesOrder',
      },
    );
    press('Insert a field into Condition as text');
    choose('Field to insert into Condition as text', /^Status/);
    expect(current().expression).toBe('total * 0.1 > deposit status');
  });
});
