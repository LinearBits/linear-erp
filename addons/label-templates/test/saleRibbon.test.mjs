import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { defaultSize, getTemplate } from '../dist/index.js';
import { atLeast, atMost } from './helpers.mjs';

function overlaps(a, b) {
  return (
    a.xMm < b.xMm + b.wMm && a.xMm + a.wMm > b.xMm && a.yMm < b.yMm + b.hMm && a.yMm + a.hMm > b.yMm
  );
}

describe('sale ribbon badge', () => {
  it('keeps SALE inside the ribbon and clear of the name and price', () => {
    const template = getTemplate('sale-ribbon-badge');
    const sizes = [
      defaultSize(template),
      { widthMm: 40, heightMm: 30 },
      { widthMm: 210, heightMm: 297 },
    ];
    for (const size of sizes) {
      const built = template.build(size, template.themes[0]);
      const frame = (id) => {
        const element = built.elements.find((item) => item.id === id);
        if (!element) throw new Error(`missing ${id}`);
        return element.frame;
      };
      const ribbon = frame('ribbon');
      const sale = frame('sale');
      const where = `${size.widthMm}x${size.heightMm}`;
      atLeast(sale.xMm, ribbon.xMm, where);
      atLeast(sale.yMm, ribbon.yMm, where);
      atMost(sale.xMm + sale.wMm, ribbon.xMm + ribbon.wMm, where);
      atMost(sale.yMm + sale.hMm, ribbon.yMm + ribbon.hMm, where);
      assert.equal(overlaps(sale, frame('name')), false, where);
      assert.equal(overlaps(sale, frame('price')), false, where);
    }
  });
});
