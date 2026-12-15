import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { PROMO_GIANT_DISCOUNT as TEMPLATE } from '../dist/promo/promo-giant-discount.js';
import { above, atLeast, atMost, below, closeTo, itEach, ptToMm } from './helpers.mjs';

const [THEME] = TEMPLATE.themes;

function texts(widthMm, heightMm) {
  return TEMPLATE.build({ widthMm, heightMm }, THEME).elements.filter(
    (element) => element.type === 'text',
  );
}

const emMm = (element) => ptToMm(element.style.sizePt);

const SHAPES = [
  [300, 120],
  [300, 100],
  [400, 80],
  [450, 40],
  [180, 100],
  [179, 100],
  [160, 100],
  [210, 210],
  [216, 270],
  [180, 320],
  [90, 160],
  [80, 400],
  [30, 300],
  [320, 90],
];

describe('promo-giant-discount', () => {
  it("sets the reference's single line on wide labels", () => {
    for (const [w, h] of [
      [300, 120],
      [400, 80],
      [180, 100],
    ]) {
      const lines = texts(w, h);
      assert.deepEqual(
        lines.map((element) => element.content),
        ['خصم ٥٠٪'],
      );
      assert.equal(lines[0].name, 'عنوان الخصم');
    }
  });

  it('stacks the word over the figures on square and tall labels', () => {
    for (const [w, h] of [
      [179, 100],
      [210, 210],
      [80, 400],
    ]) {
      const [word, figures] = texts(w, h);
      assert.deepEqual([word.content, figures.content], ['خصم', '٥٠٪']);
      assert.deepEqual([word.name, figures.name], ['كلمة الخصم', 'نسبة الخصم']);
      // Apart, so retyped copy that wraps stays out of the other line.
      atMost(word.frame.yMm + word.frame.hMm, figures.frame.yMm);
      above(figures.style.sizePt, word.style.sizePt);
    }
  });

  it('gives the single line room to spare so autoFit never shrinks it', () => {
    for (const [w, h] of [
      [300, 120],
      [180, 100],
      [400, 80],
    ]) {
      const [line] = texts(w, h);
      // The line advances about 3.99 em.
      above(line.frame.wMm, 4.1 * emMm(line));
    }
  });

  it('grows the line on strips longer than the 5:2 reference', () => {
    const reference = emMm(texts(300, 120)[0]) / 120;
    const strip = emMm(texts(400, 80)[0]) / 80;
    above(strip, reference * 1.15);
    below(strip, 0.7);
  });

  itEach(SHAPES)('gives every line a one-line box inside a %d×%d label', (w, h) => {
    for (const element of texts(w, h)) {
      const { xMm, yMm, wMm, hMm } = element.frame;
      atLeast(xMm, 0);
      atLeast(yMm, 0);
      atMost(xMm + wMm, w + 1e-6);
      atMost(yMm + hMm, h + 1e-6);
      const lineMm = ptToMm(element.style.sizePt * element.style.lineHeight);
      atLeast(hMm, lineMm, element.id);
      below(hMm, 2 * lineMm, element.id);
      const strokeRatio = (element.style.stroke?.widthMm ?? 0) / emMm(element);
      // Heavier outlines throw a mitre tick under the medial ص.
      closeTo(strokeRatio, 0.03, 4);
      below(strokeRatio, 0.032);
      assert.equal(element.style.stroke?.color, element.style.color);
    }
  });
});
