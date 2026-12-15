import { describe, expect, it, vi } from 'vitest';
import { callErpFunction } from '@erp-platform/api/client';
import { SELL_ASSET, saleDisposal } from './disposal';

vi.mock('@erp-platform/api/client', () => ({ callErpFunction: vi.fn(async () => ({})) }));

describe('saleDisposal', () => {
  it('disposes of the asset at the typed proceeds, with the note as its reason', () => {
    expect(saleDisposal({ id: 'fa-1' }, { value: 1250.5, reason: 'Sold to Acme' })).toEqual({
      id: 'fa-1',
      proceeds: 1250.5,
      reason: 'Sold to Acme',
    });
    expect(saleDisposal({ id: 'fa-1' }, { value: 0 })).toEqual({ id: 'fa-1', proceeds: 0 });
  });

  it('refuses a missing, negative or non-numeric amount', () => {
    for (const value of [null, undefined, -1, 'abc', Number.NaN]) {
      expect(() => saleDisposal({ id: 'fa-1' }, { value })).toThrow(/sold for/);
    }
  });
});

describe('SELL_ASSET', () => {
  it('asks for the proceeds on an asset in use and calls disposeAsset with them', async () => {
    expect(SELL_ASSET.from).toEqual(['active']);
    expect(SELL_ASSET.input).toMatchObject({ key: 'proceeds', type: 'money', required: true });
    await SELL_ASSET.run({ id: 'fa-2' }, { value: 300 });
    expect(callErpFunction).toHaveBeenCalledWith('disposeAsset', { id: 'fa-2', proceeds: 300 });
  });
});
