// @vitest-environment happy-dom
import { act, cleanup, renderHook, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ErpApiError } from '@erp-platform/api/http';
import {
  invalidateErpResources,
  resetErpResourcesForTests,
} from '@erp-platform/api/useErpResource';
import { useTillFeatures } from './useTillFeatures';

const api = vi.hoisted(() => ({ call: vi.fn() }));
vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: api.call,
  listEntities: vi.fn(),
  erpRequest: vi.fn(),
}));
vi.mock('@erp/hooks/useErpSession', () => ({ useErpBootstrap: () => ({ data: undefined }) }));

const answered = () => api.call.mock.calls.filter(([name]) => name === 'getPosFeatureSwitches');

beforeEach(() => {
  api.call.mockReset();
  resetErpResourcesForTests();
});
afterEach(cleanup);

describe('a till that serves tables', () => {
  it('still does when the connection drops, so its orders keep their type and service charge', async () => {
    api.call.mockResolvedValue({ hospitality_mode: true });
    const { result } = renderHook(() => useTillFeatures());
    await waitFor(() => expect(result.current.hospitalityMode).toBe(true));

    api.call.mockRejectedValue(new ErpApiError('no connection', 0));
    const before = answered().length;
    await act(async () => invalidateErpResources('pos:hospitality-enabled'));
    expect(answered().length).toBeGreaterThan(before);
    expect(result.current.hospitalityMode).toBe(true);
  });

  it('is not assumed when the server never said so', async () => {
    api.call.mockRejectedValue(new ErpApiError('no connection', 0));
    const { result } = renderHook(() => useTillFeatures());
    await waitFor(() => expect(answered().length).toBeGreaterThan(0));
    expect(result.current.hospitalityMode).toBe(false);
  });
});
