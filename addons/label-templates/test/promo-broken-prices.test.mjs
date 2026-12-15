import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { PROMO_BROKEN_PRICES } from '../dist/promo/promo-broken-prices.js';
import { above, atLeast, below, byId, centreY, closeTo } from './helpers.mjs';

const [WHITE_WALL] = PROMO_BROKEN_PRICES.themes;

describe('promo-broken-prices', () => {
  it('spreads the lettering over only half the extra height of a tall label', () => {
    const spanAt = (size) => {
      const { elements } = PROMO_BROKEN_PRICES.build(size, WHITE_WALL);
      const typeScale = Math.min(size.widthMm, size.heightMm);
      return (centreY(byId(elements, 'prices')) - centreY(byId(elements, 'brand'))) / typeScale;
    };
    const square = spanAt({ widthMm: 210, heightMm: 210 });
    closeTo(spanAt({ widthMm: 90, heightMm: 160 }), (square * (1 + 160 / 90)) / 2, 6);
    closeTo(spanAt({ widthMm: 320, heightMm: 90 }), square, 6);
  });

  it('keeps the 70 % lock-up together on stretched labels', () => {
    const square = PROMO_BROKEN_PRICES.build({ widthMm: 210, heightMm: 210 }, WHITE_WALL).elements;
    const gapAt = (elements, typeScale) => {
      const seventy = byId(elements, 'discount').frame;
      const percent = byId(elements, 'percent').frame;
      return (percent.xMm - (seventy.xMm + seventy.wMm)) / typeScale;
    };
    const squareGap = gapAt(square, 210);
    for (const size of [
      { widthMm: 320, heightMm: 90 },
      { widthMm: 90, heightMm: 160 },
    ]) {
      const elements = PROMO_BROKEN_PRICES.build(size, WHITE_WALL).elements;
      const typeScale = Math.min(size.widthMm, size.heightMm);
      closeTo(gapAt(elements, typeScale), squareGap, 6);
      const seventy = byId(elements, 'discount').frame;
      const percent = byId(elements, 'percent').frame;
      above(percent.yMm + percent.hMm, seventy.yMm);
    }
  });

  it('sizes one-line headlines so autoFit never wraps them', () => {
    const { elements } = PROMO_BROKEN_PRICES.build({ widthMm: 210, heightMm: 210 }, WHITE_WALL);
    const texts = elements.filter((element) => element.type === 'text');
    assert.deepEqual(
      texts.map((text) => text.id),
      ['brand', 'headline', 'prices', 'discount', 'percent', 'discounts-word', 'up-to'],
    );
    for (const text of texts) {
      const lineMm = (text.style.sizePt / 2.835) * text.style.lineHeight;
      atLeast(text.frame.hMm, lineMm, text.id);
      below(text.frame.hMm, 2 * lineMm, text.id);
    }
  });
});
