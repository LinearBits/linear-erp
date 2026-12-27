// @vitest-environment happy-dom
import { act, cleanup, render, screen } from '@testing-library/react';
import { afterEach, expect, it, vi } from 'vitest';
import {
  invalidateErpResources,
  resetErpResourcesForTests,
} from '@erp-platform/api/useErpResource';
import { fetchInteractions } from '../lib/customerApi';
import { InteractionsPanel } from './InteractionsPanel';

vi.mock('../lib/customerApi', async (actual) => ({
  ...(await actual<typeof import('../lib/customerApi')>()),
  fetchInteractions: vi.fn(),
}));

afterEach(() => {
  cleanup();
  resetErpResourcesForTests();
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
