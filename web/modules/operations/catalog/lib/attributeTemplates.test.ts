import { describe, expect, it } from 'vitest';
import { ATTRIBUTE_TEMPLATES, templateAttribute } from './attributeTemplates';

describe('attribute templates', () => {
  it('have unique ids and codes, and values without repeats', () => {
    expect(new Set(ATTRIBUTE_TEMPLATES.map((t) => t.id)).size).toBe(ATTRIBUTE_TEMPLATES.length);
    expect(new Set(ATTRIBUTE_TEMPLATES.map((t) => t.code)).size).toBe(ATTRIBUTE_TEMPLATES.length);
    for (const t of ATTRIBUTE_TEMPLATES) {
      expect(t.code).toMatch(/^[a-z0-9_]+$/);
      expect(new Set(t.values.map((v) => v.value.toLowerCase())).size).toBe(t.values.length);
    }
  });

  it('creates a select attribute that builds variants, swatches kept', () => {
    const colour = templateAttribute(ATTRIBUTE_TEMPLATES[0]!);
    expect(colour).toMatchObject({
      attribute_name: 'Colour',
      attribute_code: 'color',
      attribute_type: 'select',
      use_in_variants: true,
    });
    expect((colour['values'] as unknown[])[0]).toEqual({
      value: 'Black',
      display_order: 0,
      color: '#111111',
    });
    const size = templateAttribute(ATTRIBUTE_TEMPLATES[1]!);
    expect((size['values'] as unknown[])[1]).toEqual({ value: 'S', display_order: 1 });
  });
});
