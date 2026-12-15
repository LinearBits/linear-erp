/**
 * @vitest-environment happy-dom
 */
import { act, cleanup, renderHook } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { WidgetInstanceRecord } from '../lib/dashboardDesigner';
import { useWidgetPreview } from './WidgetPreviewSheet';

const query = vi.hoisted(() => vi.fn());

vi.mock('../lib/dashboardDesigner', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../lib/dashboardDesigner')>()),
  queryRemoteWidgetData: query,
}));

function widget(id: string, config: Record<string, unknown> = {}): WidgetInstanceRecord {
  return {
    id,
    dashboard_key: 'main',
    widget_type_key: 'kpi-metric',
    title: `Widget ${id}`,
    config,
    sort_order: 0,
    is_visible_default: true,
    source: 'custom',
  };
}

function deferred() {
  let resolve: (value: unknown) => void = () => undefined;
  const promise = new Promise((done) => {
    resolve = done;
  });
  return { promise, resolve };
}

beforeEach(() => {
  query.mockReset();
});
afterEach(cleanup);

describe('useWidgetPreview', () => {
  it('queries the widget in the open company and shows its answer', async () => {
    query.mockResolvedValue({ value: 3 });
    const { result } = renderHook(() => useWidgetPreview('t-1', 'c-1'));
    await act(() => result.current.open(widget('a', { period: '7d' })));
    expect(query).toHaveBeenCalledWith({
      tenant_id: 't-1',
      company_id: 'c-1',
      widget_type_key: 'kpi-metric',
      config: { period: '7d' },
      period: '7d',
    });
    expect(result.current.preview).toMatchObject({ loading: false, data: { value: 3 } });
  });

  it('keeps the later preview when an earlier answer arrives last', async () => {
    const first = deferred();
    query.mockReturnValueOnce(first.promise).mockResolvedValueOnce('second');
    const { result } = renderHook(() => useWidgetPreview('t-1', undefined));
    let pending: Promise<void> = Promise.resolve();
    act(() => {
      pending = result.current.open(widget('a'));
    });
    await act(() => result.current.open(widget('b')));
    await act(async () => {
      first.resolve('first');
      await pending;
    });
    expect(query.mock.calls[0]?.[0]).not.toHaveProperty('company_id');
    expect(result.current.preview).toMatchObject({ target: { id: 'b' }, data: 'second' });
  });

  it('drops an answer that arrives after the sheet closed', async () => {
    const answer = deferred();
    query.mockReturnValueOnce(answer.promise);
    const { result } = renderHook(() => useWidgetPreview('t-1', undefined));
    let pending: Promise<void> = Promise.resolve();
    act(() => {
      pending = result.current.open(widget('a'));
    });
    act(() => result.current.close());
    await act(async () => {
      answer.resolve('late');
      await pending;
    });
    expect(result.current.preview).toBeNull();
  });

  it('shows the query failure', async () => {
    query.mockRejectedValue(new Error('Unknown field'));
    const { result } = renderHook(() => useWidgetPreview('t-1', undefined));
    await act(() => result.current.open(widget('a')));
    expect(result.current.preview).toMatchObject({ loading: false, error: 'Unknown field' });
  });
});
