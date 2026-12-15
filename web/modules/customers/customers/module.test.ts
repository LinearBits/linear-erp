import { describe, expect, it } from 'vitest';
import { formFields } from '@erp/kit/entity';
import customers from './module';

const surface = (id: string) => {
  const found = customers.entities?.find((s) => s.id === id);
  if (!found) throw new Error(`no ${id} surface`);
  return found;
};

describe('customers module', () => {
  it('lets the customer form set the status, and says what blocking does', () => {
    const status = formFields(surface('directory'), true).find((f) => f.key === 'status');
    expect(status?.options?.map((o) => o.value)).toEqual(['active', 'vip', 'inactive', 'blocked']);
    expect(status?.hint).toMatch(/blocked customer can’t buy or be invoiced/i);
    expect(formFields(surface('directory'), false).some((f) => f.key === 'status')).toBe(true);
  });

  it('lists only customer interactions, with who logged them', () => {
    const list = surface('interactions');
    expect(list).toMatchObject({
      entity: 'CustomerInteraction',
      resource: 'customers',
      baseFilter: { entity_type: 'customer' },
      allowCreate: false,
    });
    expect(list.fields.find((f) => f.key === 'performed_by_name')).toMatchObject({
      label: 'By',
      column: true,
    });
    // Employee and supplier notes need other permissions; no list here offers them.
    expect(
      customers.entities?.filter((s) => s.entity === 'CustomerInteraction').map((s) => s.id),
    ).toEqual(['interactions']);
  });
});
