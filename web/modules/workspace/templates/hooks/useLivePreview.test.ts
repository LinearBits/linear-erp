// @vitest-environment happy-dom
import { act, renderHook } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { DocumentKind } from '../lib/catalog';
import { useLivePreview } from './useLivePreview';

type Rendered = { readonly html?: string; readonly rendered?: string };
const preview = vi.fn<(payload: { category: string; content: string }) => Promise<Rendered>>();

vi.mock('@erp-platform/api/platformApi', () => ({
  previewErpTemplate: (payload: { category: string; content: string }) => preview(payload),
}));

function deferred() {
  let resolve: (value: Rendered) => void = () => undefined;
  const promise = new Promise<Rendered>((done) => {
    resolve = done;
  });
  return { promise, resolve };
}

interface Props {
  readonly content: string;
  readonly kind: DocumentKind;
  readonly live: boolean;
}

function setup(initial: Props) {
  return renderHook((props: Props) => useLivePreview(props.content, props.kind, props.live), {
    initialProps: initial,
  });
}

beforeEach(() => {
  vi.useFakeTimers();
  preview.mockReset();
});
afterEach(() => {
  vi.useRealTimers();
});

describe('useLivePreview', () => {
  it('renders a moment after the markup stops changing', async () => {
    preview.mockResolvedValue({ html: '<p>one</p>' });
    const { result, rerender } = setup({ content: 'a', kind: 'invoice', live: true });
    rerender({ content: 'ab', kind: 'invoice', live: true });
    expect(preview).not.toHaveBeenCalled();
    await act(() => vi.advanceTimersByTimeAsync(1000));
    expect(preview).toHaveBeenCalledTimes(1);
    expect(preview).toHaveBeenCalledWith({ category: 'invoice', content: 'ab' });
    expect(result.current[0]).toEqual({ html: '<p>one</p>', error: null, busy: false });
  });

  it('reads the markup out of the server envelope', async () => {
    preview.mockResolvedValue({ data: { html: '<p>wrapped</p>' } } as Rendered);
    const { result } = setup({ content: 'a', kind: 'invoice', live: true });
    await act(() => vi.advanceTimersByTimeAsync(1000));
    expect(result.current[0].html).toBe('<p>wrapped</p>');
  });

  it('waits for renderNow while live preview is off, and skips blank markup', async () => {
    preview.mockResolvedValue({ rendered: '<p>two</p>' });
    const { result, rerender } = setup({ content: 'x', kind: 'quotation', live: false });
    await act(() => vi.advanceTimersByTimeAsync(1000));
    expect(preview).not.toHaveBeenCalled();
    await act(async () => result.current[1]());
    expect(preview).toHaveBeenCalledWith({ category: 'quotation', content: 'x' });
    expect(result.current[0].html).toBe('<p>two</p>');

    preview.mockClear();
    rerender({ content: '   ', kind: 'quotation', live: true });
    await act(() => vi.advanceTimersByTimeAsync(1000));
    expect(preview).not.toHaveBeenCalled();
  });

  it('ignores an older render that answers after a newer one', async () => {
    const slow = deferred();
    preview.mockReturnValueOnce(slow.promise).mockResolvedValueOnce({ html: 'new' });
    const { result } = setup({ content: 'a', kind: 'invoice', live: false });
    await act(async () => result.current[1]());
    await act(async () => result.current[1]());
    expect(result.current[0].html).toBe('new');
    await act(async () => slow.resolve({ html: 'old' }));
    expect(result.current[0]).toEqual({ html: 'new', error: null, busy: false });
  });

  it('drops a pending render when the markup changes before the next request starts', async () => {
    const slow = deferred();
    preview.mockReturnValueOnce(slow.promise);
    const { result, rerender } = setup({ content: 'a', kind: 'invoice', live: false });
    await act(async () => result.current[1]());
    rerender({ content: 'b', kind: 'invoice', live: false });
    await act(async () => slow.resolve({ html: 'old' }));
    expect(result.current[0]).toEqual({ html: '', error: null, busy: false });
  });

  it('keeps the last good render beside the error when a render fails', async () => {
    preview
      .mockResolvedValueOnce({ html: 'good' })
      .mockRejectedValueOnce(new Error('Unknown helper'));
    const { result } = setup({ content: 'a', kind: 'invoice', live: false });
    await act(async () => result.current[1]());
    await act(async () => result.current[1]());
    expect(result.current[0]).toEqual({ html: 'good', error: 'Unknown helper', busy: false });
  });
});
