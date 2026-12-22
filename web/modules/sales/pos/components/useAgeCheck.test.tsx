// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, renderHook, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { CartLine } from '../lib/cart';
import { AgeCheckSheet } from './AgeCheckSheet';
import { useAgeCheck } from './useAgeCheck';

vi.mock('@erp/hooks/useErpSession', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/hooks/useErpSession')>()),
  useErpCompany: () => ({ timezone: 'Africa/Cairo' }),
}));

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

const line = (name: string, minAge?: number): CartLine => ({
  key: name,
  productId: name,
  name,
  quantity: 1,
  tax: null,
  minAge,
});

describe('useAgeCheck', () => {
  const hook = (lines: readonly CartLine[], sale = 1) =>
    renderHook((props) => useAgeCheck(props), { initialProps: { sale, lines } });

  it('asks once per order, and again only for a higher age or the next order', () => {
    const { result, rerender } = hook([line('Bread')]);
    expect(result.current.asking).toBe(false);
    rerender({ sale: 1, lines: [line('Bread'), line('Beer', 18)] });
    expect(result.current).toMatchObject({ asking: true, minAge: 18, items: ['Beer'] });
    act(() => result.current.confirm());
    rerender({ sale: 1, lines: [line('Beer', 18), line('Cigarettes', 18)] });
    expect(result.current).toMatchObject({ asking: false, verifiedAge: 18 });
    rerender({ sale: 1, lines: [line('Beer', 18), line('Spirits', 21)] });
    expect(result.current).toMatchObject({ asking: true, minAge: 21, items: ['Spirits'] });
    act(() => result.current.confirm());
    expect(result.current.verifiedAge).toBe(21);
    rerender({ sale: 2, lines: [line('Beer', 18)] });
    expect(result.current).toMatchObject({ asking: true, verifiedAge: 0 });
  });

  it('put off, it still stops payment and asks again', () => {
    const { result, rerender } = hook([line('Beer', 18)]);
    act(() => result.current.putOffCheck());
    expect(result.current.asking).toBe(false);
    act(() => expect(result.current.stopsPayment()).toBe(true));
    expect(result.current.asking).toBe(true);
    rerender({ sale: 1, lines: [line('Bread')] });
    act(() => expect(result.current.stopsPayment()).toBe(false));
  });
});

describe('AgeCheckSheet', () => {
  it('names the latest birth date, and nothing a scan ends in confirms it', () => {
    vi.useFakeTimers({ now: new Date('2026-12-22T10:00:00Z'), toFake: ['Date'] });
    const onConfirm = vi.fn();
    render(<AgeCheckSheet minAge={18} items={['Beer']} onConfirm={onConfirm} onClose={vi.fn()} />);
    expect(screen.getByText(/2008 or earlier/)).toBeTruthy();
    const confirm = screen.getByRole('button', { name: 'I checked: 18 or older' });
    expect(document.activeElement).not.toBe(confirm);
    fireEvent.click(confirm);
    expect(onConfirm).toHaveBeenCalledTimes(1);
  });
});
