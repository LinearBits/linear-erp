import { describe, expect, it } from 'vitest';
import { canAccessPermission } from '@linearbits/sdk';
import { useErpCan } from './useErpSession';

describe('useErpSession', () => {
  it('registers the ERP permission aliases without the /erp router shell', () => {
    expect(useErpCan).toBeTypeOf('function');
    expect(canAccessPermission({ employee: { view: true } }, 'employees:view')).toBe(true);
    expect(canAccessPermission({ invoice: { view: false } }, 'invoices:view')).toBe(false);
  });
});
