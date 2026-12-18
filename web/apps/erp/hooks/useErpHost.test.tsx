/**
 * @vitest-environment happy-dom
 */
import { act, cleanup, render, screen } from '@testing-library/react';
import { useEffect, type ReactNode } from 'react';
import {
  PlatformHostProvider,
  usePlatformContext,
  usePlatformHost,
  type PlatformHost,
} from '@linearbits/sdk';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { replaceAppUrl } from '@/lib/navigation/appRoute';

const mock = vi.hoisted(() => ({ navigateToAppUrl: vi.fn() }));

vi.mock('@/lib/navigation/appRoute', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/lib/navigation/appRoute')>();
  return {
    ...actual,
    navigateToAppUrl: (url: string, opts?: { replace?: boolean }) =>
      mock.navigateToAppUrl(url, opts),
  };
});

import { usePlatformHostValue } from './useErpHost';

function Host({ children }: { readonly children: ReactNode }) {
  return (
    <PlatformHostProvider value={usePlatformHostValue('study-journal')}>
      {children}
    </PlatformHostProvider>
  );
}

let host: PlatformHost | null = null;

function Page() {
  const context = usePlatformContext();
  host = usePlatformHost();
  return <span data-testid="search">{context.search}</span>;
}

beforeEach(() => {
  window.history.replaceState(null, '', '/erp/m/study-journal?item=a');
});

afterEach(() => {
  cleanup();
  host = null;
  mock.navigateToAppUrl.mockReset();
});

describe('usePlatformHostValue', () => {
  it('follows a query-string change while the page stays open', () => {
    render(
      <Host>
        <Page />
      </Host>,
    );
    expect(screen.getByTestId('search').textContent).toBe('?item=a');
    act(() => replaceAppUrl('/erp/m/study-journal?item=b'));
    expect(screen.getByTestId('search').textContent).toBe('?item=b');
    expect(host?.context.search).toBe('?item=b');
    expect(host?.context.path).toBe('/erp/m/study-journal');
  });

  it('keeps its functions across URL changes', () => {
    const seen: PlatformHost[] = [];
    function Watch() {
      const current = usePlatformHost();
      useEffect(() => {
        seen.push(current);
      }, [current]);
      return null;
    }
    render(
      <Host>
        <Watch />
      </Host>,
    );
    act(() => replaceAppUrl('/erp/m/study-journal?item=c'));
    expect(seen).toHaveLength(2);
    expect(seen[1]?.navigate).toBe(seen[0]?.navigate);
    expect(seen[1]?.state).toBe(seen[0]?.state);
  });

  it('navigates in place when asked to replace', () => {
    render(
      <Host>
        <Page />
      </Host>,
    );
    const navigate = host?.navigate as
      | ((path: string, how?: { readonly replace?: boolean }) => void)
      | undefined;
    navigate?.('/erp/m/study-journal?item=d', { replace: true });
    navigate?.('/erp/m/study-journal');
    navigate?.('https://example.com/');
    expect(mock.navigateToAppUrl.mock.calls).toEqual([
      ['/erp/m/study-journal?item=d', { replace: true }],
      ['/erp/m/study-journal', undefined],
    ]);
  });
});
