import { describe, expect, it, vi } from 'vitest';
import * as useErpResourceMod from '@erp-platform/api/useErpResource';
import * as client from '@erp-platform/api/client';
import purchasing from './module';

describe('purchasing module', () => {
  it('offers cancelling an approved or sent order only to approvers', () => {
    const orders = purchasing.entities?.find((surface) => surface.id === 'orders');
    const grantsFor = (status: string) =>
      (orders?.actions ?? [])
        .filter((action) => action.label === 'Cancel order' && action.from?.includes(status))
        .map((action) => action.permission);
    expect(grantsFor('draft')).toEqual([undefined]);
    expect(grantsFor('submitted')).toEqual([undefined]);
    expect(grantsFor('rejected')).toEqual([undefined]);
    expect(grantsFor('approved')).toEqual(['purchaseorder:approve']);
    expect(grantsFor('sent')).toEqual(['purchaseorder:approve']);
  });

  it('leaves a submitted order to its approvers', () => {
    const orders = purchasing.entities?.find((surface) => surface.id === 'orders');
    const decisions = (orders?.actions ?? []).filter(
      (action) => action.from?.includes('submitted') && action.label !== 'Cancel order',
    );
    expect(decisions).toEqual([]);
  });

  it('invalidates linked purchasing caches on order, rfq, and quotation surface actions', async () => {
    const callSpy = vi.spyOn(client, 'callErpFunction').mockResolvedValue({});
    const updateSpy = vi.spyOn(client, 'updateEntity').mockResolvedValue({ id: 'rfq-1' });
    const invSpy = vi
      .spyOn(useErpResourceMod, 'invalidateErpResources')
      .mockImplementation(() => {});
    const orders = purchasing.entities?.find((s) => s.id === 'orders');
    const rfqs = purchasing.entities?.find((s) => s.id === 'rfqs');
    const quotes = purchasing.entities?.find((s) => s.id === 'quotations');

    await orders?.actions?.find((a) => a.id === 'submit')?.run({ id: 'po-1' });
    expect(invSpy).toHaveBeenCalled();
    invSpy.mockClear();

    await rfqs?.actions?.find((a) => a.id === 'send')?.run({ id: 'rfq-1' });
    expect(invSpy).toHaveBeenCalled();
    invSpy.mockClear();

    await rfqs?.actions?.find((a) => a.id === 'cancel')?.run({ id: 'rfq-1' });
    expect(invSpy).toHaveBeenCalled();
    invSpy.mockClear();

    await quotes?.actions?.find((a) => a.id === 'award')?.run({ id: 'q-1', rfq_id: 'rfq-1' });
    expect(invSpy).toHaveBeenCalled();

    callSpy.mockRestore();
    updateSpy.mockRestore();
    invSpy.mockRestore();
  });
});
