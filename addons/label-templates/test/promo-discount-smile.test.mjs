import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { PROMO_DISCOUNT_SMILE } from '../dist/promo/promo-discount-smile.js';
import {
  above,
  atLeast,
  atMost,
  below,
  byId,
  centreX,
  closeTo,
  itEach,
  segmentsCross,
} from './helpers.mjs';

const STORY = { widthMm: 180, heightMm: 320 };
const WIDE = { widthMm: 320, heightMm: 90 };

function selfIntersects(points) {
  const n = points.length;
  for (let i = 0; i < n; i += 1) {
    for (let j = i + 2; j < n; j += 1) {
      if (i === 0 && j === n - 1) continue;
      if (segmentsCross(points[i], points[(i + 1) % n], points[j], points[(j + 1) % n])) {
        return true;
      }
    }
  }
  return false;
}

describe('promo-discount-smile', () => {
  itEach(PROMO_DISCOUNT_SMILE.themes)('draws every ornament of $id as a clean outline', (theme) => {
    const { elements } = PROMO_DISCOUNT_SMILE.build(STORY, theme);
    const shapes = elements.filter((element) => element.type === 'shape');
    assert.deepEqual(
      shapes.map((shape) => shape.id),
      [
        'splash-1',
        'splash-2',
        'splash-3',
        'splash-4',
        'splash-5',
        'splash-6',
        'smile-left',
        'smile-right',
      ],
    );
    for (const shape of shapes) {
      assert.equal(shape.shape, 'path', shape.id);
      const vertices = shape.vertices ?? [];
      atLeast(vertices.length, 3, shape.id);
      atMost(vertices.length, 512, shape.id);
      const scaled = vertices.map((vertex) => ({
        x: vertex.x * shape.frame.wMm,
        y: vertex.y * shape.frame.hMm,
      }));
      assert.equal(selfIntersects(scaled), false, shape.id);
    }
  });

  it('mirrors the splashes and the smile about the centre line', () => {
    const { elements } = PROMO_DISCOUNT_SMILE.build(STORY, PROMO_DISCOUNT_SMILE.themes[0]);
    const mid = STORY.widthMm / 2;
    for (const [left, right] of [
      ['splash-1', 'splash-4'],
      ['splash-2', 'splash-5'],
      ['splash-3', 'splash-6'],
      ['smile-left', 'smile-right'],
    ]) {
      const a = byId(elements, left);
      const b = byId(elements, right);
      closeTo(centreX(a) + centreX(b), mid * 2, 6);
      closeTo(a.frame.yMm, b.frame.yMm, 6);
      closeTo(a.frame.rotationDeg ?? 0, -(b.frame.rotationDeg ?? 0), 6);
      const va = a.vertices ?? [];
      const vb = b.vertices ?? [];
      assert.equal(va.length, vb.length);
    }
  });

  it('keeps the ornaments glued to the lettering on a wide label', () => {
    const { elements } = PROMO_DISCOUNT_SMILE.build(WIDE, PROMO_DISCOUNT_SMILE.themes[0]);
    const headline = byId(elements, 'headline');
    const pct = byId(elements, 'pct');
    const typeScale = Math.min(WIDE.widthMm / 810, WIDE.heightMm / 1440);
    // The splash sits beside the word, not out at the label's edges.
    for (const id of ['splash-2', 'splash-5']) {
      const dash = byId(elements, id);
      closeTo(Math.abs(centreX(dash) - WIDE.widthMm / 2), 350 * typeScale, 6);
      above(dash.frame.yMm, headline.frame.yMm);
      below(dash.frame.yMm + dash.frame.hMm, headline.frame.yMm + headline.frame.hMm);
    }
    // The smile spans the number's width, just below it.
    const left = byId(elements, 'smile-left');
    const right = byId(elements, 'smile-right');
    atLeast(left.frame.xMm, pct.frame.xMm);
    atMost(right.frame.xMm + right.frame.wMm, pct.frame.xMm + pct.frame.wMm);
    closeTo(left.frame.wMm / left.frame.hMm, 300 / 90, 6);
  });

  it('sets Arabic copy in Cairo and the percentage in Western digits', () => {
    const { elements } = PROMO_DISCOUNT_SMILE.build(STORY, PROMO_DISCOUNT_SMILE.themes[0]);
    const headline = byId(elements, 'headline');
    const pct = byId(elements, 'pct');
    const footer = byId(elements, 'footer');
    assert.equal(headline.content, 'خصم');
    assert.equal(pct.content, '{pctOff}%');
    assert.equal(pct.style.rtl, false);
    assert.equal(footer.content, 'على {nameAr}');
    for (const text of [headline, footer]) {
      assert.equal(text.style.fontToken, 'cairo');
      assert.equal(text.style.rtl, true);
      assert.equal(text.style.align, 'center');
    }
  });

  it('thickens the display type in its own colour and drops it on yellow', () => {
    const [red, white, yellow] = PROMO_DISCOUNT_SMILE.themes;
    const style = (themeId, id) =>
      byId(PROMO_DISCOUNT_SMILE.build(STORY, themeId).elements, id).style;
    for (const themeId of [red, white, yellow]) {
      for (const id of ['headline', 'pct']) {
        const text = style(themeId, id);
        assert.equal(text.stroke?.color, text.color, `${themeId.id} ${id}`);
      }
      assert.equal(style(themeId, 'footer').stroke, undefined);
    }
    // The headline carries more faux-black than the number.
    above(
      style(red, 'headline').stroke.widthMm / style(red, 'headline').sizePt,
      style(red, 'pct').stroke.widthMm / style(red, 'pct').sizePt,
    );
    for (const id of ['headline', 'pct', 'footer']) {
      assert.equal(style(red, id).shadow, undefined, id);
      assert.equal(style(yellow, id).shadow?.color, '#cf9c00', id);
      above(style(yellow, id).shadow?.dyMm, 0, id);
    }
  });

  it('keeps the headline frame clear of the splashes', () => {
    for (const size of [STORY, WIDE, { widthMm: 90, heightMm: 160 }]) {
      const { elements } = PROMO_DISCOUNT_SMILE.build(size, PROMO_DISCOUNT_SMILE.themes[0]);
      const headline = byId(elements, 'headline');
      const left = headline.frame.xMm;
      const right = left + headline.frame.wMm;
      for (const index of [1, 2, 3, 4, 5, 6]) {
        const splash = byId(elements, `splash-${index}`);
        const { xMm, wMm } = splash.frame;
        assert.equal(xMm + wMm <= left || xMm >= right, true, `splash-${index}`);
      }
    }
  });
});
