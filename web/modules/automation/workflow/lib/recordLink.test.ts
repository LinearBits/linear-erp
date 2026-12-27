import { describe, expect, it } from 'vitest';
import type { PlatformModule } from '@linearbits/sdk';
import type { ErpRegistryValue } from '@erp/components/registryContext';
import { recordPath } from './recordLink';

const surface = (entity: string, patch: Record<string, unknown> = {}) => ({
  id: 'orders',
  entity,
  resource: 'sales_order',
  fields: [],
  ...patch,
});
const registry = (
  entities: readonly unknown[],
  patch: Partial<ErpRegistryValue> = {},
): ErpRegistryValue => ({
  modules: [{ id: 'sales', title: 'Sales', entities } as unknown as PlatformModule],
  enabledModules: new Set(['sales']),
  can: () => true,
  ...patch,
});

describe('recordPath', () => {
  it('opens the page of the record, or its list beside it', () => {
    expect(recordPath(registry([surface('SalesOrder')]), 'SalesOrder', 'a/1')).toBe(
      '/erp/sales/orders?record=a%2F1',
    );
    expect(
      recordPath(
        registry([surface('SalesOrder', { recordPage: 'orders/:id' })]),
        'salesorder',
        '7',
      ),
    ).toBe('/erp/sales/orders/7');
    expect(
      recordPath(registry([surface('SalesOrder', { recordPage: 'order' })]), 'SalesOrder', '7'),
    ).toBe('/erp/sales/order?id=7');
  });

  it('gives no link to a record the viewer cannot open', () => {
    const orders = [surface('SalesOrder')];
    expect(recordPath(registry(orders), 'Ticket', '7')).toBe('');
    expect(recordPath(registry(orders), 'SalesOrder', '')).toBe('');
    expect(recordPath(registry(orders, { can: () => false }), 'SalesOrder', '7')).toBe('');
    expect(
      recordPath(registry(orders, { enabledModules: new Set(['crm']) }), 'SalesOrder', '7'),
    ).toBe('');
  });
});
