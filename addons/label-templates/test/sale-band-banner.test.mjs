import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { SALE_BAND_BANNER } from '../dist/promo/sale-band-banner.js';
import { above, atMost, below, closeTo, excludes, includes, itEach } from './helpers.mjs';

const BANNER = { widthMm: 300, heightMm: 100 };
const TALL = { widthMm: 90, heightMm: 160 };

const themeOf = (id) => {
  const found = SALE_BAND_BANNER.themes.find((theme) => theme.id === id);
  if (!found) throw new Error(`missing theme ${id}`);
  return found;
};

function build(themeId, size = BANNER) {
  return SALE_BAND_BANNER.build(size, themeOf(themeId));
}

const shapeById = (elements, id) => elements.find((element) => element.id === id);

const headlineOf = (elements) => elements.find((element) => element.id === 'headline');

function channels(hex) {
  return [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16));
}

describe('sale-band-banner', () => {
  it('melts the solid-red band into the backdrop gradient', () => {
    const { background, elements } = build('solid-red');
    const band = shapeById(elements, 'band');
    if (!background.gradient || !band?.gradient) throw new Error('gradients');
    const from = channels(background.gradient.from);
    const to = channels(background.gradient.to);
    const at = (yMm) => from.map((c, i) => c + ((to[i] - c) * yMm) / BANNER.heightMm);
    const top = at(band.frame.yMm);
    const bottom = at(band.frame.yMm + band.frame.hMm);
    channels(band.gradient.from).forEach((c, i) => atMost(Math.abs(c - top[i]), 0.5));
    channels(band.gradient.to).forEach((c, i) => atMost(Math.abs(c - bottom[i]), 0.5));
    assert.deepEqual(
      elements.map((element) => element.id),
      ['band', 'headline'],
    );
  });

  itEach(['crimson-band', 'midnight-band'])(
    'lights the %s band with corner gloss, edges and a soft cast',
    (themeId) => {
      const ids = build(themeId).elements.map((element) => element.id);
      assert.deepEqual(
        ids.slice(0, 6),
        [1, 2, 3, 4, 5, 6].map((i) => `cast-${i}`),
      );
      includes(ids, 'highlight');
      includes(ids, 'shade');
      assert.equal(ids.filter((id) => id.startsWith('gloss-left-')).length, 5);
      assert.equal(ids.filter((id) => id.startsWith('gloss-right-')).length, 5);
      assert.equal(ids[ids.length - 1], 'headline');
    },
  );

  it('names every layer for the layers panel', () => {
    const names = build('midnight-band').elements.map((element) => element.name);
    assert.deepEqual(names, [
      ...[1, 2, 3, 4, 5, 6].map((i) => `Band shadow ${i}`),
      'Band rim',
      'Band',
      ...[1, 2, 3, 4, 5].map((i) => `Left gloss ${i}`),
      ...[1, 2, 3, 4, 5].map((i) => `Right gloss ${i}`),
      'Band top edge',
      'Band bottom edge',
      'Headline',
    ]);
    assert.deepEqual(
      build('solid-red').elements.map((element) => element.name),
      ['Band', 'Headline'],
    );
  });

  it("anchors the gloss to the band's top corners on any size", () => {
    for (const size of [BANNER, TALL, { widthMm: 320, heightMm: 90 }]) {
      const { elements } = build('crimson-band', size);
      const band = shapeById(elements, 'band');
      const left = shapeById(elements, 'gloss-left-1');
      const right = shapeById(elements, 'gloss-right-1');
      if (!band || !left || !right) throw new Error('gloss');
      closeTo(left.frame.xMm, 0, 6);
      closeTo(right.frame.xMm + right.frame.wMm, size.widthMm, 6);
      closeTo(left.frame.wMm / left.frame.hMm, 220 / 40, 6);
      below(left.frame.yMm, band.frame.yMm);
      above(left.frame.yMm + left.frame.hMm, band.frame.yMm);
    }
  });

  it("keeps the band's edge lines hairline-thin on a tall label", () => {
    const banner = shapeById(build('crimson-band').elements, 'highlight');
    const tall = shapeById(build('crimson-band', TALL).elements, 'highlight');
    const band = shapeById(build('crimson-band', TALL).elements, 'band');
    if (!banner || !tall || !band) throw new Error('highlight');
    closeTo(banner.frame.hMm, (6 * 300) / 1600, 6);
    closeTo(tall.frame.hMm, (6 * 90) / 1600, 6);
    closeTo(tall.frame.yMm, band.frame.yMm, 6);
  });

  it('backs the midnight band with a rim that shows as its keylines', () => {
    for (const size of [BANNER, TALL]) {
      const { elements } = build('midnight-band', size);
      const rim = shapeById(elements, 'rim');
      const band = shapeById(elements, 'band');
      const top = shapeById(elements, 'highlight');
      const bottom = shapeById(elements, 'shade');
      if (!rim || !band || !top || !bottom) throw new Error('keylines');
      const ids = elements.map((element) => element.id);
      assert.equal(ids.indexOf('rim'), ids.indexOf('band') - 1);
      assert.equal(rim.fill, top.fill);
      assert.equal(top.opacity, 1);
      assert.equal(bottom.opacity, 1);
      // The keylines still straddle the band's reference edges.
      const sy = size.heightMm / 533.33;
      below(top.frame.yMm, 90 * sy);
      above(top.frame.yMm + top.frame.hMm, 90 * sy);
      below(bottom.frame.yMm, 420 * sy);
      above(bottom.frame.yMm + bottom.frame.hMm, 420 * sy);
      // The rim reaches their outer edges and the band stops at their inner ones.
      closeTo(rim.frame.yMm, top.frame.yMm, 9);
      closeTo(rim.frame.yMm + rim.frame.hMm, bottom.frame.yMm + bottom.frame.hMm, 9);
      closeTo(band.frame.yMm, top.frame.yMm + top.frame.hMm, 9);
      closeTo(band.frame.yMm + band.frame.hMm, bottom.frame.yMm, 9);
    }
  });

  it('keeps the translucent crimson edges on a full-height band', () => {
    const { elements } = build('crimson-band');
    const band = shapeById(elements, 'band');
    if (!band) throw new Error('band');
    excludes(
      elements.map((element) => element.id),
      'rim',
    );
    closeTo(band.frame.yMm, (90 * 100) / 533.33, 9);
    closeTo(band.frame.hMm, (330 * 100) / 533.33, 9);
  });

  itEach([
    ['crimson-band', '#eadde1'],
    ['midnight-band', '#e2e2e2'],
  ])('shades any paper under the %s band, and white as a %s fade did', (themeId, fadeTop) => {
    const strips = build(themeId).elements.filter((element) => element.id.startsWith('cast-'));
    assert.equal(strips.length, 6);
    const tint = channels(strips[0].fill);
    for (const strip of strips) {
      assert.equal(strip.gradient, undefined);
      assert.equal(strip.fill, strips[0].fill);
    }
    below(0.299 * tint[0] + 0.587 * tint[1] + 0.114 * tint[2], 64);

    const edgeMm = (420 * BANNER.heightMm) / 533.33;
    const fadeMm = (22 * BANNER.widthMm) / 1600;
    let worst = 0;
    for (let sample = 0; sample < 240; sample += 1) {
      const depth = ((sample + 0.5) / 200) * fadeMm;
      const y = edgeMm + depth;
      const through = strips
        .filter((s) => s.frame.yMm <= y && y < s.frame.yMm + s.frame.hMm)
        .reduce((kept, s) => kept * (1 - (s.opacity ?? 1)), 1);
      const fade = Math.min(1, depth / fadeMm);
      channels(fadeTop).forEach((top, i) => {
        const was = top + (255 - top) * fade;
        const now = 255 - (255 - tint[i]) * (1 - through);
        worst = Math.max(worst, Math.abs(now - was));
      });
    }
    atMost(worst, 2.7);
  });

  it('sets one heavy line on the banner and stacks bigger on tall labels', () => {
    const banner = headlineOf(build('crimson-band').elements);
    const tall = headlineOf(build('crimson-band', TALL).elements);
    if (!banner || !tall) throw new Error('headline');
    assert.equal(banner.content, 'SALE 50%');
    assert.equal(banner.style.fontToken, 'archivo');
    assert.equal(banner.style.rtl, false);
    assert.equal(banner.style.autoFit, true);
    assert.equal(banner.style.lineHeight, 1);
    const bannerPx = (banner.style.sizePt / 2.835) * (1600 / 300);
    closeTo(bannerPx, 272, 6);
    // Tall labels start large enough for "SALE" over "50%" to fill the band.
    const tallMm = tall.style.sizePt / 2.835;
    atMost(tallMm * 2 * tall.style.lineHeight, tall.frame.hMm);
    above(tallMm, (272 * 90) / 1600);
  });
});
