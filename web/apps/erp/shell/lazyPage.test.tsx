/**
 * @vitest-environment happy-dom
 */
import { Component, Suspense, type ReactNode } from 'react';
import { cleanup, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { ModulePage } from '@linearbits/sdk';
import { lazyPage } from './lazyPage';

class Boundary extends Component<
  { readonly resetKey: string; readonly children: ReactNode },
  { readonly failed: boolean }
> {
  override state = { failed: false };
  static getDerivedStateFromError() {
    return { failed: true };
  }
  override componentDidUpdate(prev: { readonly resetKey: string }) {
    if (prev.resetKey !== this.props.resetKey && this.state.failed)
      this.setState({ failed: false });
  }
  override render() {
    return this.state.failed ? <p>page failed</p> : this.props.children;
  }
}

function Slot({ page, resetKey }: { readonly page: ModulePage; readonly resetKey: string }) {
  const Page = lazyPage(page);
  return (
    <Boundary resetKey={resetKey}>
      <Suspense fallback={<p>loading</p>}>
        <Page />
      </Suspense>
    </Boundary>
  );
}

afterEach(cleanup);

describe('lazyPage', () => {
  it('imports a page again after its chunk failed to load', async () => {
    vi.spyOn(console, 'error').mockImplementation(() => undefined);
    const load = vi
      .fn<NonNullable<ModulePage['load']>>()
      .mockRejectedValueOnce(new TypeError('Failed to fetch dynamically imported module'))
      .mockResolvedValue({ default: () => <p>page body</p> });
    const page = { path: 'orders', title: 'Orders', load } as unknown as ModulePage;

    const view = render(<Slot page={page} resetKey="a" />);
    expect(await screen.findByText('page failed')).toBeTruthy();

    view.rerender(<Slot page={page} resetKey="b" />);
    expect(await screen.findByText('page body')).toBeTruthy();
    expect(load).toHaveBeenCalledTimes(2);
  });

  it('keeps one component for a page that loaded', () => {
    const page = {
      path: 'x',
      title: 'X',
      load: async () => ({ default: () => null }),
    } as unknown as ModulePage;
    expect(lazyPage(page)).toBe(lazyPage(page));
  });
});
