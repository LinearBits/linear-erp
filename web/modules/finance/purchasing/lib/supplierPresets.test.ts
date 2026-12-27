import { expect, it } from 'vitest';
import { SUPPLIER_PRESETS } from './supplierPresets';

it('leaves the payment terms and the tax of a supplier for the person to set', () => {
  for (const { id, values, description } of SUPPLIER_PRESETS) {
    expect(values, id).not.toHaveProperty('payment_terms');
    expect(values, id).not.toHaveProperty('tax_treatment');
    expect(description, id).not.toMatch(/\bpaid\b|\btax\b/i);
  }
});
