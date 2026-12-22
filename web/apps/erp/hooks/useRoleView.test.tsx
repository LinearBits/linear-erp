/**
 * @vitest-environment happy-dom
 */
import { renderHook } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { ErpEntitySurface } from '@erp/kit/entity';
import { formFields, tableFields } from '@erp/kit/entity';

const mocks = vi.hoisted(() => ({ data: undefined as unknown }));
vi.mock('./useErpSession', () => ({ useErpBootstrap: () => ({ data: mocks.data }) }));

import { useFieldShown, useOwnBranches, useRoleSurface } from './useRoleView';

const surface = {
  id: 'products',
  entity: 'Product',
  resource: 'products',
  fields: [
    { key: 'name', label: 'Name', type: 'text', column: true },
    { key: 'cost_price', label: 'Cost', type: 'money', column: true },
    { key: 'price', label: 'Price', type: 'money', column: true },
  ],
} as unknown as ErpEntitySurface;

const keys = (fields: readonly { readonly key: string }[]) => fields.map((f) => f.key);

afterEach(() => {
  mocks.data = undefined;
});

describe('what a role shows of a screen', () => {
  it('drops a hidden field from the list and the form, and a locked one from the form', () => {
    mocks.data = {
      hiddenFields: { product: ['cost_price'] },
      readOnlyFields: { product: ['price'] },
    };
    const { result } = renderHook(() => useRoleSurface(surface));
    expect(keys(tableFields(result.current))).toEqual(['name', 'price']);
    expect(keys(formFields(result.current))).toEqual(['name']);
    const shown = renderHook(() => useFieldShown()).result.current;
    expect(shown('product', 'cost_price')).toBe(false);
    expect(shown('product', 'price')).toBe(true);
    expect(shown('customer', 'cost_price')).toBe(true);
  });

  it('leaves the screen as it is when no rule names its record type', () => {
    mocks.data = { hiddenFields: { customer: ['phone'] }, readOnlyFields: {} };
    expect(renderHook(() => useRoleSurface(surface)).result.current).toBe(surface);
    mocks.data = undefined;
    expect(renderHook(() => useRoleSurface(surface)).result.current).toBe(surface);
  });

  it('holds somebody to branches only when every role they have is limited', () => {
    const limited = { role: 'cashier', name: '', warehouseIds: ['w-1', 'w-2'] };
    mocks.data = { roles: [limited, { role: 'manager', name: '', warehouseIds: ['w-2', 'w-3'] }] };
    expect(renderHook(() => useOwnBranches()).result.current).toEqual(['w-1', 'w-2', 'w-3']);
    mocks.data = { roles: [limited, { role: 'accountant', name: '', warehouseIds: [] }] };
    expect(renderHook(() => useOwnBranches()).result.current).toEqual([]);
    mocks.data = { roles: [] };
    expect(renderHook(() => useOwnBranches()).result.current).toEqual([]);
  });
});
