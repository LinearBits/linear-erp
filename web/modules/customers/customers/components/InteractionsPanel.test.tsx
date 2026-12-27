// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, expect, it, vi } from 'vitest';
import {
  invalidateErpResources,
  resetErpResourcesForTests,
  useErpResource,
} from '@erp-platform/api/useErpResource';
import { fetchInteractions, logInteraction } from '../lib/customerApi';
import { InteractionsPanel } from './InteractionsPanel';

vi.mock('../lib/customerApi', async (actual) => ({
  ...(await actual<typeof import('../lib/customerApi')>()),
  fetchInteractions: vi.fn(),
  logInteraction: vi.fn(),
}));

afterEach(() => {
  cleanup();
  resetErpResourcesForTests();
  vi.restoreAllMocks();
});

it('keeps the history on screen when a refresh fails, and offers a retry', async () => {
  vi.mocked(fetchInteractions)
    .mockResolvedValueOnce({
      items: [{ id: 'i1', channel: 'call', direction: 'outbound', subject: 'Renewal call' }],
      total: 1,
    } as unknown as Awaited<ReturnType<typeof fetchInteractions>>)
    .mockRejectedValue(new Error('No answer'));
  render(<InteractionsPanel customerId="c1" canLog />);
  expect(await screen.findByText('Renewal call')).toBeTruthy();

  act(() => invalidateErpResources('customers:interactions:c1:'));
  expect(await screen.findByText(/No answer/)).toBeTruthy();
  expect(screen.getByText('Renewal call')).toBeTruthy();
  expect(screen.getByRole('button', { name: 'Try again' })).toBeTruthy();
});

it('refreshes follow-ups as well as interactions after logging an interaction', async () => {
  vi.mocked(fetchInteractions).mockResolvedValue({ items: [], total: 0 } as unknown as Awaited<
    ReturnType<typeof fetchInteractions>
  >);
  vi.mocked(logInteraction).mockResolvedValue(undefined);
  const followUpsFetch = vi.fn().mockResolvedValue({ follow_ups: [], total: 0 });
  function FollowUpsWatcher() {
    useErpResource('customers:follow-ups:all:0', followUpsFetch);
    return null;
  }

  render(
    <>
      <FollowUpsWatcher />
      <InteractionsPanel customerId="c1" canLog />
    </>,
  );
  expect(followUpsFetch).toHaveBeenCalledTimes(1);

  fireEvent.click(screen.getByRole('button', { name: /Log interaction/i }));
  fireEvent.change(screen.getByLabelText(/Subject/i), { target: { value: 'Call back tomorrow' } });
  fireEvent.change(screen.getByLabelText(/What happened/i), {
    target: { value: 'Confirmed pricing call for tomorrow morning.' },
  });
  await act(async () => fireEvent.submit(screen.getByRole('form', { name: 'Log an interaction' })));

  expect(logInteraction).toHaveBeenCalledTimes(1);
  expect(followUpsFetch).toHaveBeenCalledTimes(2);
});
