// @vitest-environment happy-dom
import { cleanup, fireEvent, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  choose,
  offered,
  openStep,
  optionsOf,
  refuse,
  reload,
  serve,
  set,
  step,
} from './stepEditor.testkit';
import type { WorkflowNodeData } from '../lib/types';

const PLACES = {
  records: [
    {
      type: 'SalesOrder',
      title: 'Sales order',
      module: 'sales',
      moments: [
        { key: 'record.salesorder.create', when: 'When a sales order is created' },
        { key: 'record.salesorder.status', when: 'When a sales order changes status' },
      ],
    },
  ],
  actions: [],
};

beforeEach(() => serve({ 'workflow:rule-places': { data: PLACES } }));
afterEach(cleanup);

const open = (data: Partial<WorkflowNodeData>, options: Parameters<typeof openStep>[1] = {}) =>
  openStep(step('start', 'trigger', data), { before: [], ...options });

describe('StartFields', () => {
  it('chooses the kind of record and what happens to it by name', () => {
    const { current } = open({ event: 'entity.created' });
    expect(offered('Kind of record')).toEqual([
      'Invoice',
      'Invitation',
      'Customer',
      'Sales order',
      'Leave requestapp turned off',
    ]);
    choose('Kind of record', 'Sales order');
    // A sales order is never archived or voided, so neither is offered.
    expect(optionsOf('Starts when it')).toEqual(['is created', 'moves to another status']);
    set('Starts when it', 'entity.status_changed');
    expect(optionsOf('To which status')).toEqual(['Any status', 'Draft', 'Confirmed', 'On hold']);
    set('To which status', 'confirmed');
    expect(current()).toMatchObject({
      event: 'entity.status_changed',
      entityType: 'SalesOrder',
      toStatus: 'confirmed',
    });
    choose('Kind of record', 'Customer');
    expect(current().toStatus).toBeUndefined();
  });

  it('says so when the status it waits for is not one of the record', () => {
    open({ event: 'entity.status_changed', entityType: 'SalesOrder', toStatus: 'Approved' });
    expect(
      screen.getByText(/Sales orders never have the status “Approved”, so this would not start/),
    ).toBeTruthy();
  });

  it('offers every moment to somebody who may not see where rules stand', () => {
    refuse('workflowlogic:view');
    open({ event: 'entity.created', entityType: 'SalesOrder' });
    expect(optionsOf('Starts when it')).toContain('is archived');
  });

  it('starts on a record its app keeps to itself, at the moments the app tells', () => {
    const STATUS = { name: 'status', label: 'Status', kind: 'text' };
    serve({
      'workflow:rule-places': { data: PLACES },
      'workflow:record-fields:Invitation': {
        data: [{ ...STATUS, options: ['pending', 'accepted'] }],
      },
    });
    const { current, startedFor } = open({ event: 'entity.created' });
    choose('Kind of record', 'Invitation');
    expect(optionsOf('Starts when it')).toEqual([
      'is created',
      'is changed',
      'moves to another status',
      'is deleted',
    ]);
    set('Starts when it', 'entity.status_changed');
    set('To which status', 'accepted');
    expect(current()).toMatchObject({ entityType: 'Invitation', toStatus: 'accepted' });
    // Nobody can start a workflow from an invitation: it has no page.
    set('Starts', 'manual');
    expect(startedFor()).toBe('');
    expect(offered('For which kind of record')).not.toContain('Invitation');
  });

  it('finds an event by its name, and warns about one of an app that is off', () => {
    const { current } = open({ event: 'entity.created', entityType: 'SalesOrder' });
    set('Starts', 'event');
    expect(current().event).toBe('');
    expect(offered('What happens')).toEqual(['Invoice paid', 'Leave approvedapp turned off']);
    choose('What happens', 'Invoice paid');
    expect(current().event).toBe('invoice.paid');
    choose('What happens', /^Leave approved/);
    expect(
      screen.getByText('The People app is turned off, so this does not happen here.'),
    ).toBeTruthy();
  });

  it('says when the list of events did not load, and still takes one', () => {
    serve({ 'workflow:automation-catalog': { error: 'Offline' } });
    const { current } = open({ event: 'invoice.paid' });
    expect(screen.getByRole('combobox', { name: 'What happens' })).toHaveProperty(
      'value',
      'Invoice paid',
    );
    expect(screen.getByText(/Could not load the list of events/)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(reload).toHaveBeenCalledWith('workflow:automation-catalog');
    const field = screen.getByRole('combobox', { name: 'What happens' });
    fireEvent.focus(field);
    fireEvent.change(field, { target: { value: 'invoice.voided' } });
    fireEvent.click(screen.getByRole('option', { name: 'Another event, named “invoice.voided”' }));
    expect(current().event).toBe('invoice.voided');
  });

  it('keeps the kind of record when somebody is to start it, and offers to look it up', () => {
    const onLookUp = vi.fn();
    const { current, startedFor } = open(
      { event: 'entity.created', entityType: 'SalesOrder' },
      { onLookUp },
    );
    set('Starts', 'manual');
    expect(current().event).toBe('manual');
    expect(startedFor()).toBe('SalesOrder');
    expect(
      screen.getByText('People start it from the automations of a certain sales order.'),
    ).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Add that step' }));
    expect(onLookUp).toHaveBeenCalledTimes(1);
    set('Starts', 'record');
    expect(current()).toMatchObject({ event: 'entity.created', entityType: 'SalesOrder' });
    expect(startedFor()).toBe('');
  });

  it('asks for the days and the time of a schedule in words', () => {
    const { current } = open({ event: 'manual' });
    set('Starts', 'schedule');
    set('How often', 'week');
    fireEvent.click(screen.getByRole('button', { name: 'Saturday' }));
    set('At', '07:30');
    expect(current()).toMatchObject({ event: 'cron.custom', cron: '30 7 * * 1,2,3,4,5,6' });
    set('How often', 'custom');
    expect(screen.getByLabelText('Cron schedule')).toHaveProperty('value', '30 7 * * 1,2,3,4,5,6');
  });

  it('shows when a schedule comes round next, by the clock of the company', () => {
    serve({
      'workflow:next-runs:["0 8 * * *",""]': {
        data: {
          timezone: 'Africa/Cairo',
          runs: ['2026-12-28T06:00:00Z', '2026-12-29T06:00:00Z'],
        },
      },
    });
    open({ event: 'cron.custom', cron: '0 8 * * *' });
    expect(
      screen.getByText(
        'The next times, by the clock of Africa/Cairo: Mon, Dec 28 at 08:00 · Tue, Dec 29 at 08:00',
      ),
    ).toBeTruthy();
  });

  it('says which part of a schedule cannot run', () => {
    serve({
      'workflow:next-runs:["61 * * * *",""]': {
        error: 'Invalid schedule "61 * * * *": minute: 61 is outside 0-59',
        status: 422,
      },
      'workflow:next-runs:["0 8 * * *","Cairo"]': {
        error: 'Unknown timezone "Cairo"',
        status: 422,
      },
    });
    open({ event: 'cron.custom', cron: '61 * * * *' });
    expect(screen.getByText('This schedule cannot run. Check its five parts.')).toBeTruthy();
    cleanup();
    open({ event: 'cron.custom', cron: '0 8 * * *', cronTimezone: 'Cairo' });
    expect(screen.getByText('This time zone is not known. Choose one of the list.')).toBeTruthy();
    expect(screen.queryByText(/cannot run/)).toBeNull();
  });

  it('says so when the next times could not be read', () => {
    serve({ 'workflow:next-runs:["0 8 * * *",""]': { error: 'Offline', status: 503 } });
    open({ event: 'cron.custom', cron: '0 8 * * *' });
    expect(screen.getByText(/Could not load the next times/)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: /Try again|Retry/ }));
    expect(reload).toHaveBeenCalledWith('workflow:next-runs:["0 8 * * *",""]');
  });

  it('tells what another system calls only once the workflow is stored', () => {
    const { current } = open({ event: 'manual' });
    set('Starts', 'webhook');
    expect(current().event).toBe('webhook.received');
    expect(screen.getByText(/Once the workflow is made, its first step shows/)).toBeTruthy();
    expect(screen.queryByRole('group', { name: 'Address it calls' })).toBeNull();
    cleanup();
    open(
      { event: 'webhook.received' },
      { called: { workflowId: 'w1', unsaved: false, saved: () => Promise.resolve(true) } },
    );
    expect(screen.getByRole('group', { name: 'Address it calls' })).toBeTruthy();
  });
});
