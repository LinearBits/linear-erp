// @vitest-environment happy-dom
import { act, renderHook } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import type { ErpRecord } from '@erp/kit/entity';
import { useRulesDraft } from './useRulesDraft';

const stored: ErpRecord = { id: 'p1', promotion_type: 'percentage', discount_value: 10 };

function setup(record: ErpRecord | undefined) {
  return renderHook(({ record: current }) => useRulesDraft(current), {
    initialProps: { record },
  });
}

describe('useRulesDraft', () => {
  it('starts from the stored promotion and marks edits dirty', () => {
    const { result } = setup(stored);
    expect(result.current.current?.discountValue).toBe('10');
    expect(result.current.dirty).toBe(false);
    const draft = result.current.current;
    if (!draft) throw new Error('no draft');
    act(() => result.current.edit({ ...draft, discountValue: '25' }));
    expect(result.current.current?.discountValue).toBe('25');
    expect(result.current.dirty).toBe(true);
    act(() => result.current.discard());
    expect(result.current.current?.discountValue).toBe('10');
    expect(result.current.dirty).toBe(false);
  });

  it('keeps the saved rules on screen until the promotion is read again', () => {
    const { result, rerender } = setup(stored);
    const draft = result.current.current;
    if (!draft) throw new Error('no draft');
    const edited = { ...draft, discountValue: '25' };
    act(() => result.current.edit(edited));
    act(() => result.current.saved(stored, edited));
    expect(result.current.current?.discountValue).toBe('25');
    expect(result.current.dirty).toBe(false);

    rerender({ record: stored });
    expect(result.current.current?.discountValue).toBe('25');

    rerender({ record: { ...stored, discount_value: 25 } });
    expect(result.current.current?.discountValue).toBe('25');
    expect(result.current.dirty).toBe(false);

    rerender({ record: { ...stored, discount_value: 30 } });
    expect(result.current.current?.discountValue).toBe('30');
  });

  it('keeps the saved rules over a read that started before the save landed', () => {
    const before = { ...stored, updated_at: '2026-11-30T10:00:00Z' };
    const { result, rerender } = setup(before);
    const draft = result.current.current;
    if (!draft) throw new Error('no draft');
    const edited = { ...draft, discountValue: '25' };
    act(() => result.current.edit(edited));
    act(() => result.current.saved(before, edited));

    rerender({ record: { ...before } });
    expect(result.current.current?.discountValue).toBe('25');
    expect(result.current.dirty).toBe(false);

    rerender({ record: { ...before, discount_value: 25, updated_at: '2026-11-30T10:05:00Z' } });
    expect(result.current.current?.discountValue).toBe('25');
    expect(result.current.dirty).toBe(false);

    rerender({ record: { ...before, discount_value: 30, updated_at: '2026-11-30T10:09:00Z' } });
    expect(result.current.current?.discountValue).toBe('30');
  });

  it('keeps an edit made after the save when the promotion is read again', () => {
    const { result, rerender } = setup(stored);
    const draft = result.current.current;
    if (!draft) throw new Error('no draft');
    const edited = { ...draft, discountValue: '25' };
    act(() => result.current.edit(edited));
    act(() => result.current.saved(stored, edited));
    act(() => result.current.edit({ ...draft, discountValue: '40' }));
    expect(result.current.dirty).toBe(true);
    rerender({ record: { ...stored, discount_value: 25 } });
    expect(result.current.current?.discountValue).toBe('40');
    expect(result.current.dirty).toBe(true);
  });

  it('keeps an edit made while the save was in flight, still unsaved', () => {
    const { result, rerender } = setup(stored);
    const draft = result.current.current;
    if (!draft) throw new Error('no draft');
    const sent = { ...draft, discountValue: '25' };
    act(() => result.current.edit(sent));
    act(() => result.current.edit({ ...sent, discountValue: '40' }));
    act(() => result.current.saved(stored, sent));
    expect(result.current.current?.discountValue).toBe('40');
    expect(result.current.dirty).toBe(true);
    rerender({ record: { ...stored, discount_value: 25 } });
    expect(result.current.current?.discountValue).toBe('40');
    expect(result.current.dirty).toBe(true);
  });

  it('is not dirty once an edit is put back to the stored rules', () => {
    const { result } = setup({
      ...stored,
      promotion_type: 'tiered_discount',
      tiers: [{ min_amount: 100, percentage: 5 }],
    });
    const draft = result.current.current;
    if (!draft) throw new Error('no draft');
    act(() => result.current.edit({ ...draft, discountValue: '25' }));
    expect(result.current.dirty).toBe(true);
    act(() =>
      result.current.edit({
        ...draft,
        tiers: draft.tiers.map((tier) => ({ ...tier, key: `${tier.key}-again` })),
      }),
    );
    expect(result.current.dirty).toBe(false);
  });

  it('has nothing to edit before the promotion loads', () => {
    const { result } = setup(undefined);
    expect(result.current.current).toBeNull();
    expect(result.current.dirty).toBe(false);
  });
});
