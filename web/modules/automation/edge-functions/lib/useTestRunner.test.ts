// @vitest-environment happy-dom
import { act, renderHook } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { useTestRunner } from './useTestRunner';

const callErpFunction = vi.hoisted(() =>
  vi.fn<(name: string, args: unknown) => Promise<unknown>>(),
);

vi.mock('@erp-platform/api/client', () => ({ callErpFunction }));

beforeEach(() => {
  callErpFunction.mockReset();
});

describe('useTestRunner', () => {
  it('invokes the function with the parsed payload and logs the run', async () => {
    callErpFunction.mockResolvedValue({ ok: true });
    const { result } = renderHook(() => useTestRunner());
    act(() => result.current.setPayload('{"amount":5}'));
    await act(() => result.current.invoke('calc'));
    expect(callErpFunction).toHaveBeenCalledWith('edgeFunctionsInvoke', {
      name: 'calc',
      payload: { amount: 5 },
    });
    expect(result.current.result).toEqual({ value: { ok: true } });
    expect(result.current.history).toHaveLength(1);
    expect(result.current.history[0]).toMatchObject({ name: 'calc', ok: true });
    expect(result.current.history[0]?.payload).toBe('{"amount":5}');
    expect(result.current.running).toBe(false);
  });

  it('formats valid input locally and clears obsolete results when the input changes', async () => {
    const { result } = renderHook(() => useTestRunner());
    act(() => result.current.setPayload('{"amount":5}'));
    await act(() => result.current.invoke('calc'));
    act(() => result.current.formatPayload());
    expect(result.current.payload).toBe('{\n  "amount": 5\n}');
    expect(result.current.result).toBeNull();
    act(() => result.current.clearHistory());
    expect(result.current.history).toEqual([]);
  });

  it('logs a script that threw as a failed run, not a success', async () => {
    callErpFunction.mockResolvedValue({ error: 'ReferenceError: total is not defined' });
    const { result } = renderHook(() => useTestRunner());
    await act(() => result.current.invoke('calc'));
    expect(result.current.result).toEqual({
      value: { error: 'ReferenceError: total is not defined' },
    });
    expect(result.current.history[0]).toMatchObject({
      ok: false,
      preview: 'ReferenceError: total is not defined',
    });
  });

  it('shows invalid JSON as an error run without calling the server', async () => {
    const { result } = renderHook(() => useTestRunner());
    act(() => result.current.setPayload('{oops'));
    await act(() => result.current.invoke('calc'));
    expect(callErpFunction).not.toHaveBeenCalled();
    expect(result.current.result?.value).toHaveProperty('error');
    expect(result.current.history[0]?.ok).toBe(false);
  });

  it('keeps the payload error until the payload is edited, and says the run did not parse', async () => {
    const { result } = renderHook(() => useTestRunner());
    act(() => result.current.setPayload('{oops'));
    let parsed = true;
    await act(async () => {
      parsed = await result.current.invoke('calc');
    });
    expect(parsed).toBe(false);
    expect(result.current.payloadError).toEqual(expect.any(String));
    expect(result.current.running).toBe(false);

    act(() => result.current.setPayload('{}'));
    expect(result.current.payloadError).toBeNull();
  });

  it('logs but does not show a result that lands after the draft changed', async () => {
    let resolve: (value: unknown) => void = () => undefined;
    callErpFunction.mockReturnValue(new Promise((done) => (resolve = done)));
    const { result } = renderHook(() => useTestRunner());
    let pending: Promise<boolean> = Promise.resolve(true);
    act(() => {
      pending = result.current.invoke('calc');
    });
    act(() => result.current.clearResult());
    await act(async () => {
      resolve({ late: true });
      await pending;
    });
    expect(result.current.result).toBeNull();
    expect(result.current.history).toHaveLength(1);
  });

  it('skips a blank target', async () => {
    const { result } = renderHook(() => useTestRunner());
    await act(() => result.current.invoke(''));
    expect(callErpFunction).not.toHaveBeenCalled();
    expect(result.current.history).toEqual([]);
  });
});
