/**
 * @vitest-environment happy-dom
 */
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it } from 'vitest';
import { createAppRuntime } from '@/lib/runtime/createAppRuntime';
import { RuntimeProvider } from '@/lib/runtime/RuntimeContext';
import {
  CLOCK_SKEW_THRESHOLD_MS,
  observeServerDateHeader,
  resetClockSkewForTests,
} from '@erp-platform/api/clockSkew';
import { ErpResilienceBanners } from './ErpResilienceBanners';

afterEach(() => {
  cleanup();
  sessionStorage.clear();
});

describe('ErpResilienceBanners', () => {
  it('renders offline, WS reconnecting, and dismissible clock-skew notices', () => {
    const runtime = createAppRuntime();
    resetClockSkewForTests(runtime);
    const now = Date.UTC(2026, 11, 14, 15, 0, 0);
    observeServerDateHeader(
      new Date(now - CLOCK_SKEW_THRESHOLD_MS - 180_000).toUTCString(),
      now,
      runtime,
    );

    render(
      <RuntimeProvider runtime={runtime}>
        <ErpResilienceBanners wsDisconnected />
      </RuntimeProvider>,
    );
    expect(screen.getByText(/Live updates disconnected/i)).toBeTruthy();
    expect(screen.getByText(/device clock appears off by about 8 minutes/i)).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: 'Dismiss clock warning' }));
    expect(screen.queryByText(/device clock appears off/i)).toBeNull();

    act(() => {
      window.dispatchEvent(new Event('offline'));
    });
    expect(screen.getByRole('alert').textContent).toContain('offline');
  });
});
