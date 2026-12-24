// @vitest-environment happy-dom
import { renderHook } from '@testing-library/react';
import { expect, it } from 'vitest';
import { useEdited } from './useEdited';

it('is true only while the values differ from the ones the panel opened with', () => {
  const { result, rerender } = renderHook(
    ({ name, places }: { name: string; places: readonly string[] }) => useEdited(name, places),
    { initialProps: { name: 'Mona', places: ['till-1'] } },
  );
  expect(result.current).toBe(false);
  rerender({ name: 'Mona', places: ['till-1', 'till-2'] });
  expect(result.current).toBe(true);
  rerender({ name: 'Mona', places: ['till-1'] });
  expect(result.current).toBe(false);
});
