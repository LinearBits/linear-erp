import { describe } from 'node:test';
import assert from 'node:assert/strict';
import { defaultSize, getTemplate } from '../dist/index.js';
import { itEach } from './helpers.mjs';

/** Every corner of the frame is inside the round die, with a hair of margin. */
function insideRoundDie(frame, size) {
  const cx = size.widthMm / 2;
  const cy = size.heightMm / 2;
  const radius = Math.min(size.widthMm, size.heightMm) / 2 - 0.3;
  const corners = [
    [frame.xMm, frame.yMm],
    [frame.xMm + frame.wMm, frame.yMm],
    [frame.xMm, frame.yMm + frame.hMm],
    [frame.xMm + frame.wMm, frame.yMm + frame.hMm],
  ];
  return corners.every(([x, y]) => (x - cx) ** 2 + (y - cy) ** 2 <= radius ** 2);
}

describe('round roll labels', () => {
  itEach(['lbl-round-sale', 'lbl-round-qr'])('%s keeps its copy inside the circular die', (id) => {
    const template = getTemplate(id);
    const size = defaultSize(template);
    assert.equal(size.widthMm, 24);
    assert.equal(size.heightMm, 24);
    const built = template.build(size, template.themes[0]);
    for (const element of built.elements) {
      if (element.type === 'shape' && element.shape === 'ellipse') continue;
      assert.equal(insideRoundDie(element.frame, size), true, element.id);
    }
  });
});
