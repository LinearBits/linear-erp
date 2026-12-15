import { describe } from 'node:test';
import assert from 'node:assert/strict';
import { TEMPLATE_PT_PER_MM, defaultSize } from '../dist/index.js';
import { PROMO_SPICE_SPLIT } from '../dist/promo/promo-spice-split.js';
import { above, atLeast, atMost, below, centreX, centreY, closeTo, itEach } from './helpers.mjs';

const SPLIT_RATIO = 578 / 1160;

const poster = defaultSize(PROMO_SPICE_SPLIT);

const SIZES = [
  {
    name: 'poster',
    size: { widthMm: poster.widthMm, heightMm: poster.heightMm },
  },
  { name: 'narrow', size: { widthMm: 90, heightMm: 160 } },
  { name: 'wide', size: { widthMm: 320, heightMm: 90 } },
  { name: 'A4', size: { widthMm: 210, heightMm: 297 } },
];

const CASES = PROMO_SPICE_SPLIT.themes.flatMap((theme) =>
  SIZES.map(({ name, size }) => ({ theme, name, size })),
);

function build(theme, size) {
  const label = PROMO_SPICE_SPLIT.build(size, theme);
  const byId = (id) => {
    const element = label.elements.find((candidate) => candidate.id === id);
    if (!element) throw new Error(`missing ${id}`);
    return element;
  };
  const textById = (id) => {
    const element = byId(id);
    if (element.type !== 'text') throw new Error(`${id} is not text`);
    return element;
  };
  return { label, byId, textById };
}

const emMm = (element) => element.style.sizePt / TEMPLATE_PT_PER_MM;

function rgb(hex) {
  const value = hex.replace('#', '');
  return [0, 2, 4].map((i) => parseInt(value.slice(i, i + 2), 16));
}

function luminance([r, g, b]) {
  const channel = (c) => {
    const s = c / 255;
    return s <= 0.03928 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4;
  };
  return 0.2126 * channel(r) + 0.7152 * channel(g) + 0.0722 * channel(b);
}

function contrast(a, b) {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x);
  return (hi + 0.05) / (lo + 0.05);
}

/** The colour of a top-to-bottom gradient at `t` (0 top, 1 bottom). */
function sample(gradient, t) {
  const from = rgb(gradient.from);
  const to = rgb(gradient.to);
  return from.map((c, i) => c + (to[i] - c) * t);
}

describe('promo-spice-split', () => {
  itEach(CASES)('$theme.id splits the $name poster down the same line', ({ theme, size }) => {
    const { byId } = build(theme, size);
    const split = size.widthMm * SPLIT_RATIO;
    const right = byId('right-half');
    closeTo(right.frame.xMm, split, 6);
    closeTo(right.frame.xMm + right.frame.wMm, size.widthMm, 6);
    assert.equal(right.frame.yMm, 0);
    closeTo(right.frame.hMm, size.heightMm, 6);
    const photo = byId('photo');
    assert.equal(photo.type, 'image');
    closeTo(centreX(photo), split, 6);
    below(photo.frame.xMm, split);
    above(photo.frame.xMm + photo.frame.wMm, split);
  });

  itEach(CASES)(
    '$theme.id reads «جرّب اللذّة» as one line across the $name split',
    ({ theme, size }) => {
      const { textById } = build(theme, size);
      const right = textById('headline-right');
      const left = textById('headline-left');
      assert.equal(right.content, 'جرّب');
      assert.equal(left.content, 'اللذّة');
      assert.equal(left.style.sizePt, right.style.sizePt);
      closeTo(centreY(left), centreY(right), 6);
      const split = size.widthMm * SPLIT_RATIO;
      closeTo(centreX(left), split / 2, 6);
      closeTo(centreX(right), (split + size.widthMm) / 2, 6);
    },
  );

  itEach(CASES)(
    '$theme.id keeps every $name line of copy on its own number of lines',
    ({ theme, size }) => {
      const { textById } = build(theme, size);
      const lines = [
        ['headline-left', 1],
        ['headline-right', 1],
        ['pct', 1],
        ['pct-line', 1],
        ['cta', 1],
        ['brand', 2],
      ];
      for (const [id, count] of lines) {
        const element = textById(id);
        const line = emMm(element) * element.style.lineHeight;
        // autoFit wraps as soon as one more line fits the frame's height.
        atLeast(element.frame.hMm, count * line, id);
        below(element.frame.hMm, (count + 1) * line, id);
      }
      assert.equal(textById('brand').content.split('\n').length, 2);
    },
  );

  itEach(CASES)('$theme.id glues the call to action to the $name left edge', ({ theme, size }) => {
    const { byId, textById } = build(theme, size);
    const brush = byId('cta-brush');
    const cta = textById('cta');
    assert.equal(brush.frame.xMm, 0);
    assert.equal(brush.frame.rotationDeg, cta.frame.rotationDeg);
    assert.equal(cta.content, 'تسوّق الآن');
    above(centreX(cta), brush.frame.xMm);
    below(centreX(cta), brush.frame.xMm + brush.frame.wMm);
    below(Math.abs(centreY(cta) - centreY(brush)), brush.frame.hMm * 0.05);
  });

  itEach(CASES)(
    '$theme.id fades the $name photo shadow without visible rings',
    ({ theme, size }) => {
      const { label, byId } = build(theme, size);
      const rings = label.elements.filter((element) => element.id.startsWith('photo-shadow-'));
      above(rings.length, 0);
      atMost(rings.length, 12);
      const photo = byId('photo');
      let previous = null;
      for (const ring of rings) {
        if (ring.type !== 'shape') throw new Error(`${ring.id} is a shape`);
        // A faint step per ring is what keeps the stack from banding.
        atMost(ring.opacity, 0.035, ring.id);
        closeTo(centreX(ring), centreX(rings[0]), 6);
        closeTo(centreY(ring), centreY(rings[0]), 6);
        if (previous?.type === 'shape') {
          below(ring.frame.wMm, previous.frame.wMm);
          below(ring.frame.hMm, previous.frame.hMm);
          atLeast(ring.opacity ?? 1, previous.opacity ?? 1);
        }
        previous = ring;
      }
      below(Math.abs(centreX(rings[0]) - centreX(photo)), photo.frame.wMm * 0.02);
      const photoIndex = label.elements.indexOf(photo);
      below(label.elements.indexOf(rings[rings.length - 1]), photoIndex);
    },
  );

  itEach(PROMO_SPICE_SPLIT.themes)('$id keeps its copy readable on both halves', (theme) => {
    const size = { widthMm: poster.widthMm, heightMm: poster.heightMm };
    const { label, byId, textById } = build(theme, size);
    const left = label.background.gradient;
    const rightHalf = byId('right-half');
    if (!left || rightHalf.type !== 'shape' || !rightHalf.gradient) {
      throw new Error('both halves are gradients');
    }
    const right = rightHalf.gradient;
    const brush = byId('cta-brush');
    if (brush.type !== 'shape') throw new Error('cta-brush is a shape');
    const at = (id) => centreY(byId(id)) / size.heightMm;
    const ink = (id) => rgb(textById(id).style.color);
    const checks = [
      ['headline-left', sample(left, at('headline-left')), 3],
      ['headline-right', sample(right, at('headline-right')), 3],
      ['pct', sample(left, at('pct')), 7],
      ['brand', sample(right, at('brand')), 4.5],
      ['pct-line', sample(right, at('pct-line')), 4.5],
      ['cta', rgb(brush.fill), 3],
    ];
    for (const [id, ground, minimum] of checks) {
      atLeast(contrast(ink(id), ground), minimum, id);
    }
  });
});
