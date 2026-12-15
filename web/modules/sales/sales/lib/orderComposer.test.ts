import { describe, expect, it } from 'vitest';
import { draftSignature, lineAmount, newLine } from './orderComposer';

describe('order composer drafts', () => {
  it('starts a line at one unit, free, with its own id', () => {
    const first = newLine();
    const second = newLine();
    expect(first).toMatchObject({
      productId: '',
      variantId: '',
      description: '',
      quantity: 1,
      unitPrice: 0,
    });
    expect(first.id).not.toBe(second.id);
  });

  it('prices a line by quantity times unit price, reading a blank as zero', () => {
    expect(lineAmount({ ...newLine(), quantity: 3, unitPrice: 2.5 })).toBe(7.5);
    expect(lineAmount({ ...newLine(), quantity: Number.NaN, unitPrice: 4 })).toBe(0);
  });

  it('reads a fresh form the same as a saved one and an edit as different', () => {
    const pristine = draftSignature('', '0', '', [newLine()]);
    expect(draftSignature('', '', '  ', [newLine()])).toBe(pristine);
    expect(draftSignature('', '0', '', [{ ...newLine(), description: ' Desk ' }])).toBe(
      draftSignature('', '0', '', [{ ...newLine(), description: 'Desk' }]),
    );
    expect(draftSignature('c1', '0', '', [newLine()])).not.toBe(pristine);
    expect(draftSignature('', '5', '', [newLine()])).not.toBe(pristine);
    expect(draftSignature('', '0', '', [{ ...newLine(), quantity: 2 }])).not.toBe(pristine);
  });
});
