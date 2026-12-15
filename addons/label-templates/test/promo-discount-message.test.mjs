import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { PROMO_DISCOUNT_MESSAGE as TEMPLATE } from '../dist/promo/promo-discount-message.js';
import {
  above,
  ARABIC,
  atLeast,
  atMost,
  below,
  byId,
  centreX,
  centreY,
  closeTo,
  excludes,
  itEach,
} from './helpers.mjs';

const SIZES = [
  [300, 100],
  [300, 120],
  [400, 80],
  [320, 90],
  [210, 210],
  [216, 270],
  [180, 320],
  [90, 160],
  [90, 200],
  [100, 300],
  [80, 400],
];

function build(widthMm, heightMm, themeIndex = 0) {
  return TEMPLATE.build({ widthMm, heightMm }, TEMPLATE.themes[themeIndex]).elements;
}

describe('promo-discount-message', () => {
  itEach(SIZES)('types the headline as plain copy on %d×%d', (w, h) => {
    const { content } = byId(build(w, h), 'headline');
    assert.equal(content.split('\n').join(' '), 'استمتع بخصومات تصل إلى 50%');
    // Arabic ahead of the number is what puts the sign at the far left.
    const numberLine = content.split('\n').find((line) => line.includes('50%'));
    assert.equal(ARABIC.test(numberLine?.replace('50%', '') ?? ''), true);
  });

  it('breaks the headline into more lines as the label narrows', () => {
    const lines = ([w, h]) => byId(build(w, h), 'headline').content.split('\n').length;
    assert.deepEqual(
      [
        [300, 100],
        [210, 210],
        [180, 320],
        [80, 400],
      ].map(lines),
      [1, 2, 3, 4],
    );
  });

  itEach(SIZES)('frames the store name with mirrored one-piece flourishes on %d×%d', (w, h) => {
    const elements = build(w, h);
    const store = byId(elements, 'store');
    const left = byId(elements, 'flourish-left');
    const right = byId(elements, 'flourish-right');
    for (const side of [left, right]) {
      assert.equal(side.shape, 'path');
      assert.equal(side.fill, store.style.color);
      above(centreY(side), store.frame.yMm);
      below(centreY(side), store.frame.yMm + store.frame.hMm);
    }
    atMost(left.frame.xMm + left.frame.wMm, store.frame.xMm);
    atLeast(right.frame.xMm, store.frame.xMm + store.frame.wMm);
    closeTo(centreX(left) + centreX(right), 2 * centreX(store), 6);
    closeTo(centreY(left), centreY(right), 6);
    assert.deepEqual(right.vertices, left.vertices?.map((v) => ({ x: 1 - v.x, y: v.y })).reverse());

    // Every ornament is a long rule, never a small mark that reads as a glyph.
    for (const shape of elements.filter(
      (element) => element.type === 'shape' && !element.id.startsWith('glow-'),
    )) {
      const { wMm, hMm } = shape.frame;
      above(Math.max(wMm, hMm), 2.5 * Math.min(wMm, hMm), shape.id);
    }
  });

  itEach([
    [100, 300],
    [80, 400],
  ])('hangs upright flourishes around the copy on %d×%d', (w, h) => {
    const elements = build(w, h);
    const headline = byId(elements, 'headline');
    const store = byId(elements, 'store');
    const top = byId(elements, 'flourish-top');
    const bottom = byId(elements, 'flourish-bottom');
    below(top.frame.yMm, 0.1 * h);
    below(top.frame.yMm + top.frame.hMm, headline.frame.yMm);
    above(bottom.frame.yMm, store.frame.yMm + store.frame.hMm);
    above(bottom.frame.yMm + bottom.frame.hMm, 0.9 * h);
    for (const drop of [top, bottom]) {
      closeTo(centreX(drop), centreX(headline), 6);
      assert.equal(drop.fill, store.style.color);
    }
  });

  itEach([
    [300, 100],
    [210, 210],
    [180, 320],
    [90, 200],
  ])('keeps upright flourishes off the %d×%d layouts', (w, h) => {
    const ids = build(w, h).map((element) => element.id);
    excludes(ids, 'flourish-top');
    excludes(ids, 'flourish-bottom');
  });

  itEach(SIZES)('keeps a short, bounded layer list on %d×%d', (w, h) => {
    for (const [index] of TEMPLATE.themes.entries()) {
      const elements = build(w, h, index);
      atMost(elements.length, 11);
      assert.equal(elements.filter((element) => element.id.startsWith('glow-')).length, 5);
      assert.equal(new Set(elements.map((element) => element.id)).size, elements.length);
      for (const { id, frame } of elements) {
        atLeast(frame.xMm, 0, id);
        atLeast(frame.yMm, 0, id);
        atMost(frame.xMm + frame.wMm, w + 1e-6, id);
        atMost(frame.yMm + frame.hMm, h + 1e-6, id);
      }
    }
  });
});
