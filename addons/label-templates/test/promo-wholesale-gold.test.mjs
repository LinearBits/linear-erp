import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { defaultSize as stockSize } from '../dist/index.js';
import { PROMO_WHOLESALE_GOLD } from '../dist/promo/promo-wholesale-gold.js';
import { above, atLeast, atMost, below, byId, closeTo, itEach } from './helpers.mjs';

const MM_PER_PT = 25.4 / 72;
const REF_W = 1160;
const REF_H = 1450;
const EPSILON = 1e-6;

const defaultSize = stockSize(PROMO_WHOLESALE_GOLD);

const SIZES = [
  {
    name: 'default',
    widthMm: defaultSize.widthMm,
    heightMm: defaultSize.heightMm,
  },
  { name: 'narrow', widthMm: 90, heightMm: 160 },
  { name: 'wide', widthMm: 320, heightMm: 90 },
];

const CASES = SIZES.flatMap((size) =>
  PROMO_WHOLESALE_GOLD.themes.map((theme) => ({ ...size, theme })),
);

function build(size) {
  return PROMO_WHOLESALE_GOLD.build(size, PROMO_WHOLESALE_GOLD.themes[0]);
}

function typeScale(size) {
  return Math.min(size.widthMm / REF_W, size.heightMm / REF_H);
}

function streamerFaces(elements, side) {
  return elements.filter(
    (element) => element.type === 'shape' && element.id.startsWith(`streamer-${side}-`),
  );
}

function touches(a, b) {
  return (
    a.xMm <= b.xMm + b.wMm + EPSILON &&
    b.xMm <= a.xMm + a.wMm + EPSILON &&
    a.yMm <= b.yMm + b.hMm + EPSILON &&
    b.yMm <= a.yMm + a.hMm + EPSILON
  );
}

describe('promo-wholesale-gold', () => {
  itEach(CASES)(
    'keeps every line of copy on one line at $name / $theme.id',
    ({ widthMm, heightMm, theme }) => {
      const { elements } = PROMO_WHOLESALE_GOLD.build({ widthMm, heightMm }, theme);
      const texts = elements.filter((element) => element.type === 'text');
      assert.deepEqual(
        texts.map((text) => text.id),
        ['store', 'discount', 'headline', 'date'],
      );
      for (const text of texts) {
        const line = text.style.sizePt * MM_PER_PT * text.style.lineHeight;
        // autoFit wraps whenever two lines fit the frame height.
        below(text.frame.hMm, 2 * line, text.id);
        above(text.frame.hMm, line, text.id);
      }
    },
  );

  itEach(CASES)(
    'frames the photo between the banner and the plaque at $name / $theme.id',
    ({ widthMm, heightMm, theme }) => {
      const { elements } = PROMO_WHOLESALE_GOLD.build({ widthMm, heightMm }, theme);
      const banner = byId(elements, 'banner').frame;
      const photo = byId(elements, 'photo').frame;
      const plaque = byId(elements, 'plaque-rim').frame;
      const date = byId(elements, 'date').frame;
      atLeast(photo.yMm, banner.yMm + banner.hMm);
      atMost(photo.yMm + photo.hMm, plaque.yMm);
      below(Math.abs(date.yMm + date.hMm / 2 - (plaque.yMm + plaque.hMm / 2)), 0.01);
      below(Math.abs(date.xMm + date.wMm / 2 - (plaque.xMm + plaque.wMm / 2)), 0.01);
    },
  );

  it('gives each theme its own ground, lettering on the banner and plaque', () => {
    const size = {
      widthMm: defaultSize.widthMm,
      heightMm: defaultSize.heightMm,
    };
    const [red, green] = PROMO_WHOLESALE_GOLD.themes.map((theme) =>
      PROMO_WHOLESALE_GOLD.build(size, theme),
    );
    assert.equal(red.background.fill, '#d9141c');
    assert.equal(green.background.fill, '#0e6b43');
    const colour = (build, id) => {
      const element = byId(build.elements, id);
      return element.type === 'text'
        ? element.style.color
        : element.type === 'shape'
          ? element.gradient?.from
          : undefined;
    };
    assert.equal(colour(red, 'headline'), '#8e0d12');
    assert.equal(colour(green, 'headline'), '#0b4a2e');
    assert.equal(colour(red, 'plaque'), '#b5121b');
    assert.equal(colour(green, 'plaque'), '#0b5a37');
  });

  it('draws the side streamers as twisting ribbons with light and dark faces', () => {
    const { elements } = build(SIZES[0]);
    const left = streamerFaces(elements, 'left');
    const right = streamerFaces(elements, 'right');
    assert.deepEqual(
      left.map((face) => face.id),
      [1, 2, 3, 4, 5].map((n) => `streamer-left-${n}`),
    );
    assert.equal(right.length, 4);
    for (const faces of [left, right]) {
      const tones = faces.map((face) => face.gradient?.from);
      faces.forEach((face, i) => {
        assert.equal(face.shape, 'path');
        assert.equal(tones[i], tones[i % 2]);
      });
      assert.notEqual(tones[0], tones[1]);
    }
    assert.equal(
      elements.some((element) => element.id.startsWith('curl')),
      false,
    );
  });

  itEach(SIZES)('keeps each streamer in one piece at its drawn proportions at $name', (size) => {
    const { elements } = build(size);
    const reference = streamerFaces(build(SIZES[0]).elements, 'left')[2];
    for (const side of ['left', 'right']) {
      const faces = streamerFaces(elements, side);
      faces.slice(1).forEach((face, i) => {
        assert.equal(touches(faces[i].frame, face.frame), true, face.id);
      });
    }
    const middle = streamerFaces(elements, 'left')[2];
    closeTo(middle.frame.wMm / middle.frame.hMm, reference.frame.wMm / reference.frame.hMm, 6);
    closeTo(middle.frame.wMm / typeScale(size), reference.frame.wMm / typeScale(SIZES[0]), 6);
  });

  itEach(SIZES)('rims the plaque evenly at $name', (size) => {
    const { elements } = build(size);
    const px = typeScale(size);
    const rim = byId(elements, 'plaque-rim').frame;
    const plaque = byId(elements, 'plaque').frame;
    const line = byId(elements, 'plaque-line').frame;
    closeTo(plaque.xMm - rim.xMm, 12 * px, 6);
    closeTo(plaque.yMm - rim.yMm, 12 * px, 6);
    closeTo(line.xMm - rim.xMm, 24 * px, 6);
    closeTo(line.yMm - rim.yMm, 24 * px, 6);
    closeTo(rim.xMm + rim.wMm - (plaque.xMm + plaque.wMm), 12 * px, 6);
  });

  it("keeps the artwork's banner and plaque widths where the label matches it", () => {
    const size = SIZES[0];
    const { elements } = build(size);
    const sx = size.widthMm / REF_W;
    closeTo(byId(elements, 'banner').frame.wMm, 950 * sx, 6);
    closeTo(byId(elements, 'plaque-rim').frame.wMm, 1000 * sx, 6);
  });

  it('gathers the banner, plaque and rays round the copy on a wide label', () => {
    const size = SIZES[2];
    const { elements } = build(size);
    const px = typeScale(size);
    const axis = size.widthMm / 2;
    const banner = byId(elements, 'banner').frame;
    const rim = byId(elements, 'plaque-rim').frame;
    closeTo(banner.wMm, 950 * 1.25 * px, 6);
    closeTo(rim.wMm, 1000 * 1.25 * px, 6);
    closeTo(banner.xMm + banner.wMm / 2, axis, 6);
    closeTo(rim.xMm + rim.wMm / 2, axis, 6);
    const rayCentres = elements
      .filter((element) => /^(headline|plaque)-rays-/.test(element.id))
      .map((element) => element.frame.xMm + element.frame.wMm / 2);
    assert.equal(rayCentres.length, 14);
    for (const centre of rayCentres) {
      below(Math.abs(centre - axis), 550 * 1.25 * px);
    }
  });
});
