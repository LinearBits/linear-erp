import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { CLOTHES_TEMPLATES, TEMPLATES, defaultSize, getTemplate } from '../dist/index.js';
import { above, atLeast, atMost, itEach } from './helpers.mjs';

describe('Clothes shop banner template catalog', () => {
  it('ships exactly 101 clothes shop banner templates', () => {
    assert.equal(CLOTHES_TEMPLATES.length, 101);
    const ids = CLOTHES_TEMPLATES.map((t) => t.id);
    assert.equal(new Set(ids).size, 101);
    for (const id of ids) {
      assert.equal(
        TEMPLATES.some((t) => t.id === id),
        true,
      );
      assert.equal(getTemplate(id).id, id);
    }
  });

  itEach(CLOTHES_TEMPLATES)('$id has valid metadata, themes and clothing category', (template) => {
    assert.equal(template.category, 'clothing');
    above(template.name.length, 3);
    above(template.description.length, 10);
    above(template.bestFor.length, 5);
    atLeast(template.tags.length, 3);
    atLeast(template.themes.length, 2);
    above(template.defaults?.product.price, 0);
    above(template.defaults?.product.oldPrice, template.defaults?.product.price ?? 0);
  });

  itEach(CLOTHES_TEMPLATES)(
    '$id builds within bounds on default size $defaultSizeId',
    (template) => {
      const size = defaultSize(template);

      for (const theme of template.themes) {
        const built = template.build({ widthMm: size.widthMm, heightMm: size.heightMm }, theme);
        atLeast(built.elements.length, 4);
        assert.equal(new Set(built.elements.map((el) => el.id)).size, built.elements.length);

        for (const el of built.elements) {
          atLeast(el.frame.xMm, 0);
          atLeast(el.frame.yMm, 0);
          atMost(el.frame.xMm + el.frame.wMm, size.widthMm + 0.01);
          atMost(el.frame.yMm + el.frame.hMm, size.heightMm + 0.01);
        }
      }
    },
  );

  itEach(CLOTHES_TEMPLATES)(
    '$id builds within bounds on custom wide and tall sizes',
    (template) => {
      const customSizes = [
        { widthMm: 300, heightMm: 100 },
        { widthMm: 100, heightMm: 200 },
      ];

      for (const customSize of customSizes) {
        const built = template.build(customSize, template.themes[0]);
        assert.equal(new Set(built.elements.map((el) => el.id)).size, built.elements.length);

        for (const el of built.elements) {
          atLeast(el.frame.xMm, 0);
          atLeast(el.frame.yMm, 0);
          atMost(el.frame.xMm + el.frame.wMm, customSize.widthMm + 0.01);
          atMost(el.frame.yMm + el.frame.hMm, customSize.heightMm + 0.01);
        }
      }
    },
  );
});
