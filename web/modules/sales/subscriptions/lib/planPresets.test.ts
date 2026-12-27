import { expect, it } from 'vitest';
import { SUBSCRIPTION_PRESETS } from './planPresets';

it('leaves the payment terms of a subscription to its customer', () => {
  for (const { id, values, description } of SUBSCRIPTION_PRESETS) {
    expect(values, id).not.toHaveProperty('payment_terms');
    expect(description, id).not.toMatch(/\bdue\b/);
  }
});
