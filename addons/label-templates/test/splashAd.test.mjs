import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { defaultSize, getTemplate } from '../dist/index.js';

function insidePolygon(x, y, vertices) {
  let inside = false;
  for (let i = 0, j = vertices.length - 1; i < vertices.length; j = i, i += 1) {
    const a = vertices[i];
    const b = vertices[j];
    const crosses = a.y > y !== b.y > y;
    const atX = ((b.x - a.x) * (y - a.y)) / (b.y - a.y) + a.x;
    if (crosses && x < atX) inside = !inside;
  }
  return inside;
}

/** Label frame as 0..1 inside the splash's own frame. */
function localPoint(xMm, yMm, splash) {
  return {
    x: (xMm - splash.xMm) / splash.wMm,
    y: (yMm - splash.yMm) / splash.hMm,
  };
}

describe('SVG splash ad', () => {
  it('keeps the headline inside the splash on every theme', () => {
    const template = getTemplate('ad-svg-splash');
    const size = defaultSize(template);
    for (const theme of template.themes) {
      const built = template.build(size, theme);
      const splash = built.elements.find((element) => element.id === 'splash-bg');
      const sale = built.elements.find((element) => element.id === 'sale');
      if (!splash || splash.type !== 'shape' || !splash.vertices) {
        throw new Error('missing splash');
      }
      if (!sale) throw new Error('missing headline');
      const { xMm, yMm, wMm, hMm } = sale.frame;
      const corners = [
        localPoint(xMm, yMm, splash.frame),
        localPoint(xMm + wMm, yMm, splash.frame),
        localPoint(xMm, yMm + hMm, splash.frame),
        localPoint(xMm + wMm, yMm + hMm, splash.frame),
      ];
      for (const corner of corners) {
        assert.equal(insidePolygon(corner.x, corner.y, splash.vertices), true, theme.id);
      }
    }
  });
});
