import { describe, expect, it } from 'vitest';
import { cartLineOf } from './saleLine';

describe('cartLineOf', () => {
  it('keys a plain product by its id and sells one', () => {
    expect(
      cartLineOf({ product: { id: 'p1', name: 'Latte', tax_rate: 14 }, variant: null }),
    ).toEqual({
      key: 'p1:',
      productId: 'p1',
      variantId: undefined,
      name: 'Latte',
      quantity: 1,
      tax: { rate: 14, category: '' },
    });
  });

  it('names a variant after its product and taxes it by its own settings first', () => {
    const line = cartLineOf({
      product: { id: 'p1', name: 'Latte', tax_rate: 14 },
      variant: { id: 'v2', name: 'Large', tax_category: 'exempt' },
    });
    expect(line.key).toBe('p1:v2');
    expect(line.variantId).toBe('v2');
    expect(line.name).toBe('Latte · Large');
    expect(line.tax).toEqual({ rate: null, category: 'exempt' });
  });

  it('falls back to the product tax when the variant has none', () => {
    const line = cartLineOf({
      product: { id: 'p1', name: 'Latte', tax_category: 'food' },
      variant: { id: 'v2', name: 'Small' },
    });
    expect(line.tax).toEqual({ rate: null, category: 'food' });
  });

  it('omits the repeated product prefix when the variant label already starts with it', () => {
    expect(
      cartLineOf({
        product: { id: 'p1', name: 'بدله مارشيملو' },
        variant: { id: 'v1', name: 'بدله مارشيملو 6013 - اسود*رصاصى / 5' },
      }).name,
    ).toBe('بدله مارشيملو 6013 - اسود*رصاصى / 5');
    expect(
      cartLineOf({
        product: { id: 'p2', name: 'Tea' },
        variant: { id: 'v2', name: 'Teapot' },
      }).name,
    ).toBe('Tea · Teapot');
  });
});
