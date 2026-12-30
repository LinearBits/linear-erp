// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';

const state: { fails: boolean; prefs: Record<string, unknown> } = { fails: false, prefs: {} };
const reloadMe = vi.fn();
const erpRequest = vi.fn(() => Promise.resolve({}));
const invalidate = vi.fn();

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: (prefix: string) => invalidate(prefix) as unknown,
  useErpResource: () =>
    state.fails
      ? { data: undefined, loading: false, error: 'The server is away.', reload: reloadMe }
      : {
          data: { notification_preferences: state.prefs },
          loading: false,
          error: null,
          reload: reloadMe,
        },
}));
vi.mock('@erp-platform/api/client', () => ({
  erpRequest: (...args: unknown[]) => erpRequest(...(args as [])),
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ title, children }: { readonly title: string; readonly children: ReactNode }) => (
    <section aria-label={title}>{children}</section>
  ),
}));

import NotificationPreferencesPage from './NotificationPreferencesPage';

afterEach(() => {
  cleanup();
  state.fails = false;
  state.prefs = {};
  reloadMe.mockClear();
  erpRequest.mockClear();
  invalidate.mockClear();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

function Search() {
  return <output data-testid="search">{useLocation().search}</output>;
}

function renderAt(url: string) {
  render(
    <MemoryRouter initialEntries={[url]}>
      <NotificationPreferencesPage />
      <Search />
    </MemoryRouter>,
  );
}

describe('NotificationPreferencesPage', () => {
  it('pauses emails for a chosen duration and locks other switches during the write', async () => {
    let finish!: (value: Record<string, unknown>) => void;
    erpRequest.mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          finish = resolve;
        }),
    );
    renderAt('/erp/collaboration/notification-preferences');
    fireEvent.change(screen.getByLabelText('Pause emails for'), { target: { value: '1' } });
    const start = Date.now();
    fireEvent.click(screen.getByRole('switch', { name: /^Do not disturb/ }));
    const mentions = screen.getByRole('switch', { name: /^Mentions/ });
    expect(mentions).toHaveProperty('disabled', true);
    fireEvent.click(mentions);
    expect(erpRequest).toHaveBeenCalledTimes(1);
    expect(erpRequest).toHaveBeenCalledWith('/api/v1/auth/me', {
      method: 'PATCH',
      body: { notification_preferences: { dnd: { enabled: true, until: expect.any(String) } } },
    });
    const [, request] = erpRequest.mock.calls[0] as unknown as [
      string,
      { body: { notification_preferences: { dnd: { until: string } } } },
    ];
    expect(
      Date.parse(request.body.notification_preferences.dnd.until) - start,
    ).toBeGreaterThanOrEqual(3_600_000);
    expect(Date.parse(request.body.notification_preferences.dnd.until) - start).toBeLessThan(
      3_601_000,
    );
    await act(async () => finish({}));
    expect(mentions).toHaveProperty('disabled', false);
  });

  it('filters by current channel and updates every type in one request', async () => {
    renderAt('/erp/collaboration/notification-preferences?channel=email');
    fireEvent.change(screen.getByLabelText('Show notification types'), { target: { value: 'on' } });
    expect(screen.queryByRole('switch', { name: /^Mentions/ })).toBeNull();
    await act(async () => fireEvent.click(screen.getByRole('button', { name: /^Turn off all/ })));
    expect(erpRequest).toHaveBeenCalledTimes(1);
    expect(screen.getByText(/No matching types/)).toBeTruthy();
  });

  it('saves a switch at once', async () => {
    renderAt('/erp/collaboration/notification-preferences');
    const mentions = screen.getByRole('switch', { name: /^Mentions/ });
    expect(mentions.getAttribute('aria-checked')).toBe('true');
    await act(async () => {
      fireEvent.click(mentions);
      await Promise.resolve();
    });
    expect(erpRequest).toHaveBeenCalledWith('/api/v1/auth/me', {
      method: 'PATCH',
      body: { notification_preferences: { inApp: { mention: false } } },
    });
    expect(invalidate).toHaveBeenCalledWith('auth:me:notification-preferences');
  });

  it('keeps the channel in the address', () => {
    renderAt('/erp/collaboration/notification-preferences?channel=email');
    expect(screen.getByText(/Sent to the address on your account\./)).toBeTruthy();
    expect(screen.getByRole('switch', { name: /^Mentions/ }).getAttribute('aria-checked')).toBe(
      'false',
    );
    fireEvent.click(screen.getByRole('button', { name: 'In the app' }));
    expect(screen.getByTestId('search').textContent).toBe('');
  });

  it('says when Do not disturb ends', () => {
    state.prefs = {
      dnd: { enabled: true, until: new Date(Date.now() + 3_600_000).toISOString() },
    };
    renderAt('/erp/collaboration/notification-preferences');
    expect(screen.getByText(/^No emails until .+\. Notifications still arrive/)).toBeTruthy();
  });

  it('offers a retry when the preferences cannot load', () => {
    state.fails = true;
    renderAt('/erp/collaboration/notification-preferences');
    expect(screen.getByText('Could not load your preferences')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(reloadMe).toHaveBeenCalledTimes(1);
  });
});
