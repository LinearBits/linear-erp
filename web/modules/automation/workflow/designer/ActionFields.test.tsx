// @vitest-environment happy-dom
import { cleanup, fireEvent, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  CATALOG,
  choose,
  offered,
  openStep,
  optionsOf,
  ORDER_FIELDS,
  serve,
  set,
  step,
} from './stepEditor.testkit';
import { backendNodeToCanvas, canvasNodeToBackend } from '../lib/graph';
import type { WorkflowNodeData } from '../lib/types';

beforeEach(() => serve());
afterEach(cleanup);

const press = (name: string) => fireEvent.click(screen.getByRole('button', { name }));
const action = (actionType: string, params: Record<string, unknown> = {}) =>
  step('do', 'action', { actionType, params });
const paramsOf = (data: WorkflowNodeData) => data.params ?? {};

describe('ActionFields', () => {
  it('changes fields of the record that started the run, chosen by name, with values that fit', () => {
    const { current } = openStep(action('update_record'));
    choose('Kind of record', 'Sales order');
    // The record is the one the run is about, without anybody typing its id.
    expect(screen.getByRole('combobox', { name: 'Which one' })).toHaveProperty(
      'value',
      'This sales order',
    );
    // What is asked for stands above where it comes from.
    expect(screen.getByLabelText('Where “Which one” comes from').previousSibling?.textContent).toBe(
      'Which one*',
    );
    press('Add a field');
    expect(document.activeElement).toBe(screen.getByRole('combobox', { name: 'Field 1' }));
    choose('Field 1', 'Status');
    expect(document.activeElement).toBe(screen.getByRole('combobox', { name: 'Field 1' }));
    set('Status', 'on_hold');
    press('Add a field');
    expect(offered('Field 2')).not.toContain('Status');
    choose('Field 2', 'Due date');
    set('Where “Due date” comes from', 'nothing');
    expect(screen.getByText('The step empties this field of the record.')).toBeTruthy();
    expect(paramsOf(current())).toEqual({
      entityType: 'SalesOrder',
      entityId: '{{entity.id}}',
      data: { status: 'on_hold', due_date: null },
    });
  });

  it('stores a field the company made itself where the record keeps it, and lists it by name', () => {
    const edited = action('update_record', {
      entityType: 'SalesOrder',
      entityId: '{{entity.id}}',
      data: { status: 'draft' },
    });
    const { current } = openStep(edited);
    press('Add a field');
    choose('Field 2', 'Region');
    set('Region', 'Giza');
    const stored = canvasNodeToBackend({ ...edited, data: current() });
    expect(stored.inputs?.find(({ name }) => name === 'data')?.value).toEqual({
      status: 'draft',
      custom_fields: { region: 'Giza' },
    });
    press('Write it as text');
    const text = screen.getByLabelText<HTMLTextAreaElement>(/^Fields to change/);
    expect(JSON.parse(text.value)).toEqual({ status: 'draft', custom_fields: { region: 'Giza' } });

    cleanup();
    openStep(backendNodeToCanvas(stored));
    expect(screen.getByRole('combobox', { name: 'Field 2' })).toHaveProperty('value', 'Region');
    expect(screen.getByLabelText('Region')).toHaveProperty('value', 'Giza');
    expect(screen.queryByText(/^This kind of record has no field/)).toBeNull();
  });

  it('offers no list or document to type a value into, but names one that is set', () => {
    serve({
      'workflow:record-fields:SalesOrder': {
        data: [...ORDER_FIELDS, { name: 'tags', label: 'Labels', kind: 'data' }],
      },
    });
    openStep(
      action('update_record', {
        entityType: 'SalesOrder',
        entityId: '{{entity.id}}',
        data: { tags: ['new'] },
      }),
    );
    expect(screen.getByRole('combobox', { name: 'Field 1' })).toHaveProperty('value', 'Labels');
    expect(screen.getByText(/^Set to a list or a group of values/)).toBeTruthy();
    expect(screen.queryByText(/^This kind of record has no field/)).toBeNull();
    press('Add a field');
    expect(offered('Field 2')).toContain('Status');
    expect(offered('Field 2')).not.toContain('Labels');
  });

  it('forgets the record of another kind, and picks one by name', () => {
    const { current } = openStep(
      action('update_record', { entityType: 'SalesOrder', entityId: '{{entity.id}}' }),
    );
    choose('Kind of record', 'Customer');
    expect(paramsOf(current())['entityId']).toBe('{{entity.customer_id}}');
    set('Where “Which one” comes from', 'fixed');
    set('Which one: Customer', 'c-7');
    expect(paramsOf(current())['entityId']).toBe('c-7');
  });

  it('says which fields a new record still needs, and adds them', () => {
    serve({
      'workflow:record-fields:Invoice': {
        data: [
          { name: 'customer_id', label: 'Customer', kind: 'record', record: 'Customer' },
          { name: 'invoice_number', label: 'Number', kind: 'text' },
          { name: 'currency', label: 'Currency', kind: 'text' },
          { name: 'due_date', label: 'Due date', kind: 'date' },
        ],
      },
    });
    const { current } = openStep(action('create_invoice', { data: { due_date: '{{date}}' } }));
    expect(screen.getByText('Also needs Customer.')).toBeTruthy();
    press('Add it');
    expect(paramsOf(current())['data']).toEqual({ due_date: '{{date}}', customer_id: '' });
    expect(screen.queryByText(/^Also needs/)).toBeNull();
  });

  it('keeps an object it cannot list as text, and switches a listed one to text and back', () => {
    const { current } = openStep(
      action('update_record', {
        entityType: 'SalesOrder',
        entityId: '{{entity.id}}',
        data: { status: 'draft' },
      }),
    );
    press('Write it as text');
    const text = screen.getByLabelText(/^Fields to change/);
    expect(JSON.parse((text as HTMLTextAreaElement).value)).toEqual({ status: 'draft' });
    fireEvent.change(text, { target: { value: '{"status": ' } });
    expect(screen.getByText('This is not valid JSON yet')).toBeTruthy();
    expect(
      screen.getByText('This says more than a list of fields can show, so it stays text.'),
    ).toBeTruthy();
    fireEvent.change(text, { target: { value: '{"status": "confirmed"}' } });
    press('Show as a list');
    expect(screen.getByLabelText('Status')).toHaveProperty('value', 'confirmed');
    expect(paramsOf(current())['data']).toBe('{"status": "confirmed"}');
  });

  it('writes a message with fields put in by name, and reads it back in words', () => {
    const { current } = openStep(action('notify', { title: 'Order ' }));
    press('Insert a field into Title');
    choose('Field to insert into Title', 'Order number');
    expect(paramsOf(current())['title']).toBe('Order {{entity.order_number}}');
    expect(screen.getByText('Order number').closest('p')?.textContent).toBe(
      'Reads: Order Order number',
    );
  });

  it('sends to a person or to a role by name, without a code to type', () => {
    const { current } = openStep(action('notify'));
    expect(optionsOf('Where “Send to” comes from')).toEqual([
      'A certain person',
      'The person who started it',
      'Written as text',
    ]);
    set('Send to: AssignableMember', 'u-1');
    expect(paramsOf(current())['userId']).toBe('u-1');
    set('Where “Send to” comes from', 'starter');
    expect(paramsOf(current())['userId']).toBe('{{user.id}}');
    set('Or to everyone with the role', 'inventory_manager');
    expect(paramsOf(current())['role']).toBe('inventory_manager');
    set('Or to everyone with the role', '__own');
    set('Role your company made: Role', 'r-1');
    expect(paramsOf(current())['role']).toBe('r-1');
  });

  it('asks who may decide later once an approval waits only so long', () => {
    const { current } = openStep(
      action('request_approval', { title: 'Approve it', approverType: 'role' }),
    );
    expect(screen.queryByLabelText(/^Who may decide then/)).toBeNull();
    set('Let others decide too after (hours)', '24');
    set('Who may decide then', 'company_admin');
    expect(paramsOf(current())).toMatchObject({
      escalateAfterHours: '24',
      escalateToRole: 'company_admin',
    });
    set('Let others decide too after (hours)', '0');
    expect(screen.queryByLabelText(/^Who may decide then/)).toBeNull();
  });

  it('says that a search may refuse a field, once one is chosen', () => {
    openStep(action('find_record', { entityType: 'SalesOrder' }));
    expect(screen.queryByText(/^A search does not take every field/)).toBeNull();
    press('Add what to search by');
    choose('Field 1', 'Status');
    expect(screen.getByText(/^A search does not take every field/)).toBeTruthy();
  });

  it('shows a stored choice the list does not have, instead of another one', () => {
    openStep(action('create_task', { title: 'Call them', priority: 'normal' }));
    expect(screen.getByLabelText('Priority')).toHaveProperty('value', 'normal');
    expect(optionsOf('Priority')).toEqual(['Not set', 'normal', 'Low', 'Medium', 'High', 'Urgent']);
  });

  it('offers the facts a rule asks for, and what earlier steps answered', () => {
    serve({
      'workflow:automation-catalog': {
        data: {
          ...CATALOG,
          rules: [
            {
              key: 'sales.credit_check',
              title: 'Credit check',
              description: '',
              module: 'sales',
              moduleEnabled: true,
              kind: 'decision',
              representation: 'table',
              source: 'platform',
              published: true,
              hasUnpublishedChanges: false,
              asks: [{ name: 'amount', label: 'Order amount', kind: 'number' }],
              answers: [],
              entities: ['SalesOrder'],
            },
          ],
        },
      },
    });
    const { current } = openStep(action('business_rule', { ruleKey: 'sales.credit_check' }));
    expect(screen.getByText('None: it decides on the record that started the run.')).toBeTruthy();
    press('Add a field');
    choose('Field 1', 'Order amount');
    set('Where “Order amount” comes from', 'field');
    choose('Order amount', 'Total');
    expect(paramsOf(current())['input']).toEqual({ amount: '{{entity.total}}' });
  });

  it('only offers what can be done to the kind of record, and drops it for another kind', () => {
    const { current } = openStep(
      action('record_action', { entityType: 'SalesOrder', entityId: '{{entity.id}}' }),
    );
    expect(optionsOf('What to do with it')).toEqual(['Choose an action', 'Confirm']);
    set('What to do with it', 'confirm');
    expect(paramsOf(current())['action']).toBe('confirm');
    expect(offered('Kind of record')).toEqual(['Invoice', 'Sales order']);
    choose('Kind of record', 'Invoice');
    expect(paramsOf(current())).toMatchObject({ entityType: 'Invoice', action: '' });
    expect(optionsOf('What to do with it')).toEqual(['Choose an action', 'Void (reason required)']);
  });

  it('names the step after another action until somebody named it', () => {
    const { current } = openStep(step('do', 'action', { title: 'Action', actionType: 'notify' }));
    set('Action', 'send_email');
    expect(current()).toMatchObject({ actionType: 'send_email', title: 'Send email' });
    set('Action', 'create_task');
    expect(current().title).toBe('Create task');
  });
});

describe('LogicStep', () => {
  const odd = step('odd', 'logic', {
    backendType: 'math-round',
    backend: {
      type: 'math-round',
      name: 'Round',
      inputs: [
        { name: 'digits', value: 2, type: 'number' },
        { name: 'mode', value: '', type: 'string' },
      ],
    },
  });

  it('says what a step without an editor does, and how to put an action in its place', () => {
    const onReplace = vi.fn();
    serve({
      'workflow:automation-catalog': {
        data: {
          ...CATALOG,
          stepTypes: { 'math-round': { name: 'Round a number', description: 'Rounds it.' } },
        },
      },
    });
    openStep(odd, { onReplace });
    expect(screen.getByText('Round a number.').closest('p')?.textContent).toBe(
      'Round a number. Rounds it.',
    );
    expect(document.body.textContent).not.toContain('linear-erp');
    press('Replace with an action');
    expect(onReplace).toHaveBeenCalledTimes(1);
    const settings = screen.getByText('Its settings, for developers').closest('details');
    expect(settings?.open).toBe(false);
    expect(settings?.textContent).toContain('"digits": 2');
    expect(settings?.textContent).not.toContain('"mode"');
  });

  it('offers no replacement to somebody who may only look', () => {
    openStep(odd);
    expect(screen.getByText('Math round.')).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Replace with an action' })).toBeNull();
  });
});
