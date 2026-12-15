import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { PROMO_SLANTED_PERCENT } from '../dist/promo/promo-slanted-percent.js';
import { ARABIC, atLeast, below, closeTo, itEach } from './helpers.mjs';

const MM_PER_PT = 25.4 / 72;
const SQUARE = { widthMm: 210, heightMm: 210 };
const STORY = { widthMm: 180, heightMm: 320 };
const BANNER = { widthMm: 320, heightMm: 90 };
const SIZES = [
  SQUARE,
  { widthMm: 216, heightMm: 270 },
  STORY,
  { widthMm: 90, heightMm: 160 },
  { widthMm: 69, heightMm: 100 },
  { widthMm: 80, heightMm: 400 },
  { widthMm: 200, heightMm: 100 },
  { widthMm: 300, heightMm: 120 },
  BANNER,
  { widthMm: 400, heightMm: 80 },
];
const LOCKUP_IDS = ['percent-value', 'percent-sign', 'off'];

function textsOf(size, theme = PROMO_SLANTED_PERCENT.themes[0]) {
  const texts = PROMO_SLANTED_PERCENT.build(size, theme).elements.filter(
    (element) => element.type === 'text',
  );
  return (id) => {
    const found = texts.find((element) => element.id === id);
    if (!found) throw new Error(`missing ${id}`);
    return found;
  };
}

/** Centre offsets of "%" and "OFF" from the "25", in ems of the 25. */
function lockupOffsets(size) {
  const text = textsOf(size);
  const value = text('percent-value');
  const em = value.style.sizePt * MM_PER_PT;
  const cx = (e) => e.frame.xMm + e.frame.wMm / 2;
  const cy = (e) => e.frame.yMm + e.frame.hMm / 2;
  return ['percent-sign', 'off'].flatMap((id) => [
    (cx(text(id)) - cx(value)) / em,
    (cy(text(id)) - cy(value)) / em,
  ]);
}

describe('promo-slanted-percent', () => {
  itEach(SIZES)('keeps the 25 %/OFF lockup rigid on $widthMm×$heightMm', (size) => {
    const expected = lockupOffsets(SQUARE);
    lockupOffsets(size).forEach((offset, index) => closeTo(offset, expected[index], 6));
  });

  itEach(SIZES)('gives every line exactly one line box of room on $widthMm×$heightMm', (size) => {
    const text = textsOf(size);
    for (const id of [...LOCKUP_IDS, 'headline']) {
      const element = text(id);
      const line = element.style.sizePt * MM_PER_PT * element.style.lineHeight;
      atLeast(element.frame.hMm, line, id);
      below(element.frame.hMm, 2 * line, id);
    }
  });

  it('sets the 25 flush right and %/OFF flush left of the gutter', () => {
    const text = textsOf(SQUARE);
    const [value, sign, off] = LOCKUP_IDS.map(text);
    assert.equal(value.style.align, 'right');
    assert.deepEqual([sign.style.align, off.style.align], ['left', 'left']);
    closeTo(sign.frame.xMm, off.frame.xMm, 6);
    for (const element of [value, sign, off]) {
      assert.equal(element.style.valign, 'bottom', element.id);
    }
  });

  itEach(SIZES)(
    'puts the word beside the lockup on banners, below it elsewhere, on $widthMm×$heightMm',
    (size) => {
      const text = textsOf(size);
      const headline = text('headline').frame;
      const value = text('percent-value').frame;
      const off = text('off').frame;
      if (size.widthMm / size.heightMm >= 2) {
        atLeast(headline.xMm, off.xMm + off.wMm);
      } else {
        atLeast(headline.yMm, value.yMm + value.hMm);
      }
    },
  );

  it('names every layer in Arabic for the layers panel', () => {
    for (const element of PROMO_SLANTED_PERCENT.build(SQUARE, PROMO_SLANTED_PERCENT.themes[0])
      .elements) {
      assert.match(element.name, ARABIC, element.id);
    }
  });

  it('lifts the white type with a hard shadow only on the pale ground', () => {
    for (const theme of PROMO_SLANTED_PERCENT.themes) {
      const text = textsOf(SQUARE, theme);
      const shadowed = theme.id === 'cream-berry';
      for (const id of LOCKUP_IDS) {
        assert.equal(Boolean(text(id).style.shadow), shadowed, `${theme.id}/${id}`);
        assert.equal(text(id).style.stroke?.color, theme.accent);
      }
      assert.equal(text('headline').style.shadow, undefined);
    }
  });
});
