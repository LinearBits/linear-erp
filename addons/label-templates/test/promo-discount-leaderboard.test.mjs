import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { PROMO_DISCOUNT_LEADERBOARD as template } from '../dist/promo/promo-discount-leaderboard.js';
import {
  above,
  atLeast,
  atMost,
  below,
  byId,
  closeTo,
  itEach,
  ptToMm,
  sizeOf,
} from './helpers.mjs';

const SIZES = [
  ['leaderboard-5x1', sizeOf('leaderboard-5x1')],
  ['banner-3x1', sizeOf('banner-3x1')],
  ['banner-5x2', sizeOf('banner-5x2')],
  ['social-1x1', sizeOf('social-1x1')],
  ['story-9x16', sizeOf('story-9x16')],
  ['custom 90x160', { widthMm: 90, heightMm: 160 }],
  ['custom 320x90', { widthMm: 320, heightMm: 90 }],
  ['custom 400x40', { widthMm: 400, heightMm: 40 }],
];

const text = (elements, id) => byId(elements, id);
const centreX = (frame) => frame.xMm + frame.wMm / 2;
const centreY = (frame) => frame.yMm + frame.hMm / 2;
const right = (frame) => frame.xMm + frame.wMm;

describe('promo-discount-leaderboard', () => {
  it('lays the reference artboard 1:1 onto the 400 x 80 mm leaderboard', () => {
    const { elements } = template.build(sizeOf('leaderboard-5x1'), template.themes[0]);
    // 1600 x 320 px onto 400 x 80 mm is 0.25 mm per px on both axes.
    assert.deepEqual(byId(elements, 'badge').frame, {
      xMm: 618 * 0.25,
      yMm: 20 * 0.25,
      wMm: 364 * 0.25,
      hMm: 52 * 0.25,
    });
    assert.deepEqual(byId(elements, 'footer').frame, {
      xMm: 470 * 0.25,
      yMm: 214 * 0.25,
      wMm: 660 * 0.25,
      hMm: 68 * 0.25,
    });
    assert.deepEqual(byId(elements, 'splash-2').frame, {
      xMm: (315 - 105 / 2) * 0.25,
      yMm: (165 - 18 / 2) * 0.25,
      wMm: 105 * 0.25,
      hMm: 18 * 0.25,
    });
  });

  itEach(SIZES)('keeps the headline, badge and rule in proportion at %s', (_label, size) => {
    for (const theme of template.themes) {
      const { elements } = template.build(size, theme);
      const pct = text(elements, 'pct');
      const discount = text(elements, 'discount');
      const footer = text(elements, 'footer');
      const badge = byId(elements, 'badge').frame;
      const ruleLeft = byId(elements, 'rule-left').frame;
      const ruleRight = byId(elements, 'rule-right').frame;

      // خصم and the number share one size and meet at the gap.
      assert.equal(discount.style.sizePt, pct.style.sizePt);
      assert.equal(discount.style.align, 'left');
      assert.equal(pct.style.align, 'right');
      assert.equal(pct.style.rtl, false);
      below(right(pct.frame), discount.frame.xMm);

      // One scale for type and shapes: nothing is stretched.
      const mmPerPx = badge.wMm / 364;
      closeTo(badge.hMm / mmPerPx, 52, 6);
      closeTo(ruleLeft.hMm / mmPerPx, 8, 6);
      closeTo(pct.style.sizePt / mmPerPx, 124 * 2.835, 6);

      // Centred composition, with the rule parting around the م's tail.
      closeTo(centreX(badge), size.widthMm / 2, 6);
      closeTo(centreX(footer.frame), size.widthMm / 2, 6);
      const tail = discount.frame.xMm + 14 * mmPerPx;
      below(right(ruleLeft), tail - 8 * mmPerPx);
      above(ruleRight.xMm, tail + 8 * mmPerPx);

      // Rows keep their order from top to bottom.
      below(badge.yMm + badge.hMm, ruleLeft.yMm);
      below(ruleLeft.yMm, footer.frame.yMm);
    }
  });

  itEach(SIZES)(
    'fits the store and product names on one line before wrapping at %s',
    (_label, size) => {
      const { elements } = template.build(size, template.themes[0]);
      const badgePanel = byId(elements, 'badge-panel').frame;
      const rule = byId(elements, 'rule-left').frame;
      for (const id of ['store', 'footer']) {
        const element = text(elements, id);
        const lineMm = ptToMm(element.style.sizePt) * element.style.lineHeight;
        // Room for one full-size line, but two lines only once the copy
        // would have to shrink below about half size on one line.
        above(element.frame.hMm, lineMm * 1.01, id);
        atMost(element.frame.hMm, lineMm * 1.125, id);
      }
      const store = text(elements, 'store').frame;
      above(centreY(store), badgePanel.yMm);
      below(centreY(store), badgePanel.yMm + badgePanel.hMm);
      above(text(elements, 'footer').frame.yMm, rule.yMm + rule.hMm);
    },
  );

  itEach([
    ['leaderboard-5x1', sizeOf('leaderboard-5x1'), 144.5],
    ['custom 400x40', { widthMm: 400, heightMm: 40 }, 144.5],
    ['custom 320x90', { widthMm: 320, heightMm: 90 }, 123.39],
    ['banner-3x1', sizeOf('banner-3x1'), 54.5],
    ['social-1x1', sizeOf('social-1x1'), 54.5],
    ['story-9x16', sizeOf('story-9x16'), 54.5],
  ])('tucks the splashes in towards the headline at %s', (_label, size, gapPx) => {
    const { elements } = template.build(size, template.themes[0]);
    const mmPerPx = byId(elements, 'badge').frame.wMm / 364;
    const splash = byId(elements, 'splash-2').frame;
    const ruleLeft = byId(elements, 'rule-left').frame;
    closeTo((ruleLeft.xMm - right(splash)) / mmPerPx, gapPx, 1);
    // Never narrower than 1000 px of composition across the label.
    atLeast(size.widthMm / mmPerPx, 1000 - 1e-6);
    const mirror = byId(elements, 'splash-5').frame;
    closeTo(centreX(mirror) - size.widthMm / 2, size.widthMm / 2 - centreX(splash), 6);
  });
});
