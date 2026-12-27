// @vitest-environment happy-dom
import { useLayoutEffect, type ChangeEvent } from 'react';
import { act, cleanup, renderHook } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({
  call: vi.fn(),
  toast: vi.fn(),
  refresh: vi.fn(),
  widen: vi.fn(),
}));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: mocks.toast }),
}));
vi.mock('@erp-platform/api/client', () => ({ callErpFunction: mocks.call }));
vi.mock('@erp-platform/api/useErpResource', () => ({ invalidateErpResources: mocks.refresh }));

import { useReconciliationActions } from './useReconciliationActions';
import { useBankStatementPreview } from './useBankStatementPreview';

const CSV = 'Date,Description,Amount\n2026-10-01,Deposit,50';

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (error: unknown) => void;
  const promise = new Promise<T>((done, fail) => {
    resolve = done;
    reject = fail;
  });
  return { promise, resolve, reject };
}

function fileEvent(name: string, source: Promise<string> = Promise.resolve(CSV)) {
  const arrayBuffer = () => source.then((text) => new TextEncoder().encode(text).buffer);
  return {
    target: { files: [{ name, arrayBuffer }], value: name },
  } as unknown as ChangeEvent<HTMLInputElement>;
}

function renderActions() {
  return renderHook(
    ({ accountId, decimals }) =>
      useReconciliationActions({
        accountId,
        decimals,
        data: undefined,
        range: { from: '2026-11-01', to: '2026-11-30' },
        onWiden: mocks.widen,
      }),
    { initialProps: { accountId: 'bank-a', decimals: 2 } },
  );
}

beforeEach(() => {
  vi.clearAllMocks();
  mocks.call.mockReset().mockResolvedValue({ imported: 1 });
});
afterEach(cleanup);

describe('bank statement selection and import', () => {
  it('invalidates a previous account completion before the new account runs layout effects', () => {
    let completePreviousAccount: (() => boolean) | undefined;
    const completionChecks: boolean[] = [];
    const { result, rerender } = renderHook(
      ({ accountId }) => {
        const statement = useBankStatementPreview(accountId, 2);
        useLayoutEffect(() => {
          if (accountId === 'bank-b' && completePreviousAccount) {
            completionChecks.push(completePreviousAccount());
          }
        }, [accountId]);
        return statement;
      },
      { initialProps: { accountId: 'bank-a' } },
    );
    completePreviousAccount = result.current.isCurrentScope;
    rerender({ accountId: 'bank-b' });
    expect(completionChecks).toEqual([false]);
  });

  it('keeps the latest file when an earlier read fails later', async () => {
    const first = deferred<string>();
    const { result } = renderActions();
    let pending!: Promise<void>;
    act(() => {
      pending = result.current.onFile(fileEvent('first.csv', first.promise));
    });
    const latestEvent = fileEvent('latest.csv');
    await act(async () => result.current.onFile(latestEvent));
    expect(latestEvent.target.value).toBe('');
    await act(async () => {
      first.reject(new Error('Earlier file unreadable'));
      await pending;
    });
    expect(result.current.preview?.fileName).toBe('latest.csv');
    expect(result.current.preview?.lines[0]?.amount).toBe(50);
    expect(result.current.parseError).toBeNull();
  });

  it('does not restore a cancelled file when its read completes', async () => {
    const source = deferred<string>();
    const { result } = renderActions();
    let pending!: Promise<void>;
    act(() => {
      pending = result.current.onFile(fileEvent('cancelled.csv', source.promise));
    });
    act(() => result.current.cancelPreview());
    await act(async () => {
      source.resolve(CSV);
      await pending;
    });
    expect(result.current.preview).toBeNull();
    await act(async () => result.current.importPreview());
    expect(mocks.call).not.toHaveBeenCalled();
  });

  it.each([
    { accountId: 'bank-b', decimals: 2 },
    { accountId: 'bank-a', decimals: 3 },
  ])(
    'discards a parsed preview when its account or currency precision changes: %j',
    async (next) => {
      const { result, rerender } = renderActions();
      await act(async () => result.current.onFile(fileEvent('bank-a.csv')));
      expect(result.current.preview).not.toBeNull();
      rerender(next);
      expect(result.current.preview).toBeNull();
      await act(async () => result.current.importPreview());
      expect(mocks.call).not.toHaveBeenCalled();
    },
  );

  it('ignores a pending file read after changing bank accounts', async () => {
    const source = deferred<string>();
    const { result, rerender } = renderActions();
    let pending!: Promise<void>;
    act(() => {
      pending = result.current.onFile(fileEvent('bank-a.csv', source.promise));
    });
    rerender({ accountId: 'bank-b', decimals: 2 });
    await act(async () => {
      source.resolve(CSV);
      await pending;
    });
    expect(result.current.preview).toBeNull();
    expect(result.current.parseError).toBeNull();
  });

  it('finishes an import in its original account without changing a newly opened account', async () => {
    const imported = deferred<{ imported: number }>();
    mocks.call.mockReturnValue(imported.promise);
    const { result, rerender } = renderActions();
    await act(async () => result.current.onFile(fileEvent('bank-a.csv')));
    let pending!: Promise<void>;
    act(() => {
      pending = result.current.importPreview();
    });
    expect(mocks.call).toHaveBeenCalledWith('importBankStatement', {
      account_id: 'bank-a',
      lines: [{ date: '2026-10-01', description: 'Deposit', reference: '', amount: 50 }],
    });
    rerender({ accountId: 'bank-b', decimals: 2 });
    await act(async () => result.current.onFile(fileEvent('bank-b.csv')));
    await act(async () => {
      imported.resolve({ imported: 1 });
      await pending;
    });
    expect(result.current.preview?.fileName).toBe('bank-b.csv');
    expect(mocks.widen).not.toHaveBeenCalled();
    expect(mocks.refresh).toHaveBeenCalledWith('fn:getBankReconciliation:');
  });

  it('keeps a newer file selected while an earlier import finishes in the same account', async () => {
    const imported = deferred<{ imported: number }>();
    mocks.call.mockReturnValue(imported.promise);
    const { result } = renderActions();
    await act(async () => result.current.onFile(fileEvent('first.csv')));
    let pending!: Promise<void>;
    act(() => {
      pending = result.current.importPreview();
    });
    await act(async () => result.current.onFile(fileEvent('next.csv')));
    await act(async () => {
      imported.resolve({ imported: 1 });
      await pending;
    });
    expect(result.current.preview?.fileName).toBe('next.csv');
    expect(mocks.widen).toHaveBeenCalledWith('2026-10-01', '2026-11-30');
  });

  it('does not widen a reopened account when its earlier activation finishes importing', async () => {
    const imported = deferred<{ imported: number }>();
    mocks.call.mockReturnValue(imported.promise);
    const { result, rerender } = renderActions();
    await act(async () => result.current.onFile(fileEvent('original-bank-a.csv')));
    let pending!: Promise<void>;
    act(() => {
      pending = result.current.importPreview();
    });
    rerender({ accountId: 'bank-b', decimals: 2 });
    rerender({ accountId: 'bank-a', decimals: 2 });
    await act(async () => result.current.onFile(fileEvent('reopened-bank-a.csv')));
    await act(async () => {
      imported.resolve({ imported: 1 });
      await pending;
    });
    expect(result.current.preview?.fileName).toBe('reopened-bank-a.csv');
    expect(mocks.widen).not.toHaveBeenCalled();
    expect(mocks.call).toHaveBeenCalledTimes(1);
    expect(mocks.refresh).toHaveBeenCalledWith('fn:getBankReconciliation:');
  });
});
