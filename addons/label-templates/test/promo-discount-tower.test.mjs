import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { PROMO_DISCOUNT_TOWER as tower } from '../dist/promo/promo-discount-tower.js';
import { above, atLeast, below, closeTo, itEach, sizeOf } from './helpers.mjs';

const GROUP_TEXT = ['store', 'pct', 'product', 'limited'];

function centre(elements, id) {
  const element = elements.find((candidate) => candidate.id === id);
  if (!element) throw new Error(`Missing element ${id}`);
  return {
    x: element.frame.xMm + element.frame.wMm / 2,
    y: element.frame.yMm + element.frame.hMm / 2,
  };
}

describe('promo-discount-tower layouts', () => {
  itEach(['skyscraper-1x5', 'story-9x16'])(
    'stacks store, deal, product and footer down the middle of %s',
    (sizeId) => {
      const size = sizeOf(sizeId);
      for (const theme of tower.themes) {
        const { elements } = tower.build(size, theme);
        const points = ['store', 'headline', ...GROUP_TEXT.slice(1)].map((id) =>
          centre(elements, id),
        );
        const ys = points.map((point) => point.y);
        assert.deepEqual(
          ys,
          [...ys].sort((a, b) => a - b),
        );
        for (const point of points) {
          closeTo(point.x, size.widthMm / 2, 6);
        }
      }
    },
  );

  itEach(['leaderboard-5x1', 'banner-3x1', 'banner-5x2'])(
    'reads right to left in one row on %s',
    (sizeId) => {
      const size = sizeOf(sizeId);
      const { elements } = tower.build(size, tower.themes[0]);
      const points = GROUP_TEXT.map((id) => centre(elements, id));
      const xs = points.map((point) => point.x);
      assert.deepEqual(
        xs,
        [...xs].sort((a, b) => b - a),
      );
      const pct = centre(elements, 'pct');
      const headline = centre(elements, 'headline');
      closeTo(headline.x, pct.x, 6);
      below(headline.y, pct.y);
    },
  );

  itEach(['social-1x1', 'social-4x5'])(
    'sets store and deal over product and footer on %s',
    (sizeId) => {
      const size = sizeOf(sizeId);
      const { elements } = tower.build(size, tower.themes[0]);
      const [store, pct, product, limited] = GROUP_TEXT.map((id) => centre(elements, id));
      const middle = size.widthMm / 2;
      above(store.x, middle);
      above(product.x, middle);
      below(pct.x, middle);
      below(limited.x, middle);
      below(store.y, product.y);
      below(pct.y, limited.y);
    },
  );

  it('gives every layer a unique id and name', () => {
    const { elements } = tower.build(sizeOf('skyscraper-1x5'), tower.themes[0]);
    assert.equal(new Set(elements.map((element) => element.id)).size, elements.length);
    assert.equal(new Set(elements.map((element) => element.name)).size, elements.length);
  });

  itEach(['headline', 'pct', 'limited'])(
    'sizes the %s frame to one line so a longer retype wraps between words',
    (id) => {
      const { elements } = tower.build(sizeOf('skyscraper-1x5'), tower.themes[0]);
      const text = elements.find((element) => element.id === id);
      assert.equal(text?.type, 'text');
      if (text?.type !== 'text') return;
      const lineMm = (text.style.sizePt / 2.835) * text.style.lineHeight;
      atLeast(text.frame.hMm, lineMm);
      below(text.frame.hMm, lineMm * 1.6);
    },
  );

  it('drops a deep backdrop-toned shadow under the discount copy', () => {
    for (const theme of tower.themes) {
      const { elements } = tower.build(sizeOf('skyscraper-1x5'), theme);
      for (const id of ['headline', 'pct']) {
        const text = elements.find((element) => element.id === id);
        if (text?.type !== 'text') throw new Error(`Missing ${id}`);
        above(text.style.shadow?.dyMm, 0);
        assert.equal(text.style.shadow?.blurMm, 0);
        assert.notEqual(text.style.shadow?.color, text.style.color);
      }
    }
  });

  it('sets larger type in a row than a tower squeezed into a banner would', () => {
    const size = sizeOf('banner-3x1');
    const pct = tower.build(size, tower.themes[0]).elements.find((element) => element.id === 'pct');
    const towerScale = Math.min(size.widthMm / 280, size.heightMm / 1400);
    assert.equal(pct?.type, 'text');
    if (pct?.type !== 'text') return;
    above(pct.style.sizePt, 145 * towerScale * 2.835 * 1.5);
  });
});
