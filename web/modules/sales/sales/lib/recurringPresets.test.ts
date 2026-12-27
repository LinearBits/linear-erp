import { expect, it } from 'vitest';
import { RECURRING_PRESETS } from './recurringPresets';

it('leaves the payment terms of a recurring invoice to its customer', () => {
  for (const { id, values, description } of RECURRING_PRESETS) {
    expect(values, id).not.toHaveProperty('payment_terms');
    expect(description, id).not.toMatch(/\bdue\b/);
  }
});
