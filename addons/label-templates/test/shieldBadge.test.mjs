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

function localPoint(xMm, yMm, shield) {
  return {
    x: (xMm - shield.xMm) / shield.wMm,
    y: (yMm - shield.yMm) / shield.hMm,
  };
}

describe('premium shield badge', () => {
  it('keeps the brand, name, and price inside the shield', () => {
    const template = getTemplate('premium-shield-badge');
    const size = defaultSize(template);
    const built = template.build(size, template.themes[0]);
    const shield = built.elements.find((element) => element.id === 'shield');
    if (!shield || shield.type !== 'shape' || !shield.vertices) {
      throw new Error('missing shield');
    }
    for (const id of ['brand', 'name', 'price']) {
      const element = built.elements.find((item) => item.id === id);
      if (!element) throw new Error(`missing ${id}`);
      const { xMm, yMm, wMm, hMm } = element.frame;
      const corners = [
        localPoint(xMm, yMm, shield.frame),
        localPoint(xMm + wMm, yMm, shield.frame),
        localPoint(xMm, yMm + hMm, shield.frame),
        localPoint(xMm + wMm, yMm + hMm, shield.frame),
      ];
      for (const corner of corners) {
        assert.equal(
          insidePolygon(corner.x, corner.y, shield.vertices),
          true,
          `${id} ${corner.x},${corner.y}`,
        );
      }
    }
  });
});
