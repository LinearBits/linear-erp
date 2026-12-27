import { describe, expect, it } from 'vitest';
import support from '../module';

const surfaces = (support.entities ?? []).filter((surface) =>
  ['Ticket', 'SupportCase'].includes(surface.entity),
);

describe('the form of a ticket and of a support case', () => {
  it('asks everything the support rule reads', () => {
    expect(surfaces).toHaveLength(2);
    for (const surface of surfaces) {
      const keys = surface.fields.filter((field) => !field.readOnly).map((field) => field.key);
      expect(keys).toEqual(
        expect.arrayContaining(['priority', 'category', 'customer_id', 'channel', 'opened_at']),
      );
    }
  });

  it('fills in only fields it has from a ready-made request', () => {
    for (const surface of surfaces) {
      const keys = surface.fields.map((field) => field.key);
      for (const preset of surface.presets ?? []) {
        expect(keys).toEqual(expect.arrayContaining(Object.keys(preset.values)));
        expect(preset.values).toHaveProperty('category');
      }
    }
  });
});
