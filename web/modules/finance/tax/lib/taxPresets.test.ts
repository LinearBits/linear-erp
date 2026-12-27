import { describe, expect, it } from 'vitest';
import tax from '../module';
import { TAX_RATE_PRESETS, TAX_ZONE_STARTERS } from './taxPresets';

const surface = (id: string) => {
  const found = tax.entities?.find((item) => item.id === id);
  if (!found) throw new Error(id);
  return found;
};

// The server adds up every active rate of the default zone and skips a rate of 0%.
describe('tax presets', () => {
  it('offer no rate that would leave the tax as it is or add to it by surprise', () => {
    for (const { id, values, description } of TAX_RATE_PRESETS) {
      expect(values['rate'] ?? 1, id).toBeGreaterThan(0);
      expect(values, `${id} is for some goods only`).not.toHaveProperty('product_category');
      expect(description, id).toBeTruthy();
    }
    const { suggestions, hint } =
      surface('rates').fields.find((field) => field.key === 'product_category') ?? {};
    expect(suggestions).toBeUndefined();
    expect(hint).toContain('added to the others');
  });

  it('never make a zone without rates the one that sales use', async () => {
    const zones = surface('zones');
    expect(zones.loadPresets).toBeUndefined();
    for (const { id, payload, description } of TAX_ZONE_STARTERS) {
      expect(payload['is_default'], id).toBe(false);
      expect(description, id).toMatch(/^A zone without rates\./);
    }
  });
});
