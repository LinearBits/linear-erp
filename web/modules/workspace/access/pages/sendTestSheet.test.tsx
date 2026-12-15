/**
 * @vitest-environment happy-dom
 */
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import type { ReactNode } from 'react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { deliveryOutcome, readDeliveries } from '../lib/webhookLogs';
import {
  defaultTestEvent,
  readTestResult,
  testEventOptions,
  testResultHeadline,
} from '../lib/webhookTest';

const mocks = vi.hoisted(() => ({ call: vi.fn() }));

vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  callErpFunction: mocks.call,
}));

vi.mock('@erp-platform/api/useErpResource', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/useErpResource')>()),
  invalidateErpResources: vi.fn(),
}));

import { SendTestSheet, TestResultPanel } from './SendTestSheet';

const wrap = (node: ReactNode) => render(<MemoryRouter>{node}</MemoryRouter>);

beforeEach(() => mocks.call.mockReset());
afterEach(cleanup);

describe('test send results', () => {
  it('reads the answer and names what happened', () => {
    const ok = readTestResult({
      success: true,
      status_code: 200,
      duration_ms: 84,
      event: 'sale.created',
    });
    expect(testResultHeadline(ok)).toEqual({ title: 'Delivered', tone: 'good' });
    expect(testResultHeadline(readTestResult({ status_code: 500 }))).toEqual({
      title: 'Answered HTTP 500',
      tone: 'bad',
    });
    expect(testResultHeadline(readTestResult({ status_code: 404 })).tone).toBe('warn');
    expect(testResultHeadline(readTestResult({ error_kind: 'timeout' })).title).toBe('Timed out');
    expect(testResultHeadline(readTestResult({ error_kind: 'tls' })).title).toBe(
      'Secure connection failed',
    );
    expect(readTestResult({ error_kind: 'something-new' }).errorKind).toBe('network');
    expect(readTestResult(null).errorKind).toBeNull();
  });

  it('offers the events the webhook sends, first one first', () => {
    expect(testEventOptions(['invoice.paid', 'sale.created']).map((o) => o.value)).toEqual([
      'invoice.paid',
      'sale.created',
    ]);
    expect(defaultTestEvent(['invoice.paid', 'sale.created'])).toBe('invoice.paid');
    const all = testEventOptions(['*', 'custom.thing']);
    expect(all[0]).toEqual({ value: 'sale.created', label: 'Sale made', group: 'Sales' });
    expect(all.at(-1)).toEqual({ value: 'custom.thing', label: 'Custom thing', group: 'Other' });
    expect(defaultTestEvent(['*'])).toBe('sale.created');
  });

  it('marks test sends in the delivery log as their own outcome', () => {
    const { rows } = readDeliveries({
      items: [
        { id: 't1', success: true, is_test: true },
        { id: 't2', success: false, is_test: true },
      ],
    });
    expect(rows.map((r) => deliveryOutcome(r).label)).toEqual(['Test delivered', 'Test failed']);
  });

  it('shows the status, time and start of the reply in place', () => {
    wrap(
      <TestResultPanel
        webhookId="w-1"
        result={readTestResult({
          success: false,
          event: 'invoice.paid',
          log_id: 'log-9',
          status_code: 500,
          duration_ms: 240,
          response_body: '{"error":"boom"}',
          response_truncated: true,
          error: 'The endpoint answered with HTTP 500; a delivery counts when it answers 2xx.',
        })}
      />,
    );
    const panel = screen.getByRole('region', { name: 'Test result' });
    expect(within(panel).getAllByRole('status')[0]!.textContent).toBe('Answered HTTP 500');
    expect(within(panel).getByText('Invoice paid')).toBeTruthy();
    expect(within(panel).getByText('HTTP 500')).toBeTruthy();
    expect(within(panel).getByText('240 ms')).toBeTruthy();
    expect(within(panel).getByText('Start of the reply')).toBeTruthy();
    expect(within(panel).getByText('{"error":"boom"}')).toBeTruthy();
    expect(within(panel).getByText(/a delivery counts when it answers 2xx/)).toBeTruthy();
    expect(
      within(panel).getByRole('link', { name: 'See it in the delivery log' }).getAttribute('href'),
    ).toMatch(/\/webhooks\/w-1\?outcome=test&delivery=log-9$/);
  });

  it('explains a request that got no answer', () => {
    wrap(
      <TestResultPanel
        webhookId="w-1"
        result={readTestResult({
          event: 'sale.created',
          error_kind: 'refused',
          error:
            'The endpoint refused the connection; check that its server is running and listening on that port.',
        })}
      />,
    );
    const panel = screen.getByRole('region', { name: 'Test result' });
    expect(within(panel).getAllByRole('status')[0]!.textContent).toBe('Connection refused');
    expect(within(panel).getByText('No response')).toBeTruthy();
    expect(within(panel).getByText(/refused the connection/)).toBeTruthy();
    expect(within(panel).queryByText('Reply')).toBeNull();
  });
});

describe('Send test event sheet', () => {
  const hook = {
    id: 'w-1',
    url: 'https://hooks.example.com/in',
    events: ['stock.low', 'sale.created'],
    status: 'disabled',
  };

  it('sends the picked event and shows the answer', async () => {
    mocks.call.mockResolvedValue({
      success: true,
      event: 'sale.created',
      log_id: 'log-1',
      status_code: 204,
      duration_ms: 31,
    });
    wrap(<SendTestSheet hook={hook} onClose={vi.fn()} />);
    const dialog = screen.getByRole('dialog', { name: 'Send test event' });
    expect(within(dialog).getByText(/This webhook is paused/)).toBeTruthy();
    const event = within(dialog).getByRole('combobox', { name: /Event/ }) as HTMLSelectElement;
    expect(event.value).toBe('stock.low');
    fireEvent.change(event, { target: { value: 'sale.created' } });
    await act(async () => {
      fireEvent.click(within(dialog).getByRole('button', { name: 'Send test event' }));
    });
    expect(mocks.call).toHaveBeenCalledWith('sendTestWebhook', {
      webhook_id: 'w-1',
      event: 'sale.created',
    });
    expect(within(dialog).getAllByRole('status')[0]!.textContent).toBe('Delivered');
    expect(within(dialog).getByText('HTTP 204')).toBeTruthy();
  });

  it('says why a test could not be sent', async () => {
    mocks.call.mockRejectedValueOnce(
      new Error(
        'This webhook has had 5 tests in the last minute. Wait a minute, then send another.',
      ),
    );
    wrap(<SendTestSheet hook={hook} onClose={vi.fn()} />);
    const dialog = screen.getByRole('dialog', { name: 'Send test event' });
    await act(async () => {
      fireEvent.click(within(dialog).getByRole('button', { name: 'Send test event' }));
    });
    expect(within(dialog).getByText(/Wait a minute, then send another/)).toBeTruthy();
    expect(within(dialog).queryByRole('region', { name: 'Test result' })).toBeNull();
  });
});
