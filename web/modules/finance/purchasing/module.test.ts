import { describe, expect, it } from 'vitest';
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
});
