/**
 * @vitest-environment happy-dom
 */
import { cleanup, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { LoadFailed } from './CommerceBlocks';
import { ErpFormError } from './ErpFormError';

const announce = vi.hoisted(() => vi.fn());
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  announce,
}));

afterEach(() => {
  cleanup();
  announce.mockClear();
});

describe('quiet failures are spoken', () => {
  it('announces a quiet compact failure once, politely, without its retry or focus', () => {
    const retry = vi.fn();
    const view = render(<LoadFailed quiet what="the takings" error="Timed out" onRetry={retry} />);
    expect(announce).toHaveBeenCalledTimes(1);
    expect(announce).toHaveBeenCalledWith('Could not load the takings. Timed out', 'polite', {
      merge: true,
    });
    expect(document.activeElement).toBe(document.body);
    view.rerender(<LoadFailed quiet what="the takings" error="Timed out" onRetry={vi.fn()} />);
    expect(announce).toHaveBeenCalledTimes(1);
    view.rerender(<LoadFailed quiet what="the takings" error="Offline" onRetry={retry} />);
    expect(announce).toHaveBeenCalledTimes(2);
    expect(announce).toHaveBeenLastCalledWith('Could not load the takings. Offline', 'polite', {
      merge: true,
    });
  });

  it('leaves the speaking to announce(), with the quiet box’s own live region off', () => {
    const view = render(<ErpFormError quiet>Could not load the tills.</ErpFormError>);
    expect(screen.getByRole('status').getAttribute('aria-live')).toBe('off');
    view.rerender(<ErpFormError>Could not load the tills.</ErpFormError>);
    expect(screen.getByRole('alert').hasAttribute('aria-live')).toBe(false);
    view.rerender(<LoadFailed quiet what="the takings" onRetry={vi.fn()} />);
    expect(screen.getByRole('status').getAttribute('aria-live')).toBe('off');
  });

  it('merges quiet failures that arrive together', () => {
    render(
      <>
        <LoadFailed quiet what="coupons" error="Offline" onRetry={vi.fn()} />
        <LoadFailed quiet what="redemptions" error="Offline" onRetry={vi.fn()} />
      </>,
    );
    expect(announce.mock.calls).toEqual([
      ['Could not load coupons. Offline', 'polite', { merge: true }],
      ['Could not load redemptions. Offline', 'polite', { merge: true }],
    ]);
  });

  it('leaves an alert to its role, and never repeats it once it turns quiet', () => {
    const view = render(<ErpFormError>Could not load the tills.</ErpFormError>);
    expect(screen.getByRole('alert')).toBeTruthy();
    expect(announce).not.toHaveBeenCalled();
    view.rerender(<ErpFormError quiet>Could not load the tills.</ErpFormError>);
    expect(announce).not.toHaveBeenCalled();
    view.rerender(<ErpFormError quiet>Could not load the role.</ErpFormError>);
    expect(announce).toHaveBeenCalledWith('Could not load the role.', 'polite', { merge: true });
  });
});
