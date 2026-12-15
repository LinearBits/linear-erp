import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import {
  COMPACT_TEMPLATES,
  STOCK_SIZES,
  TEMPLATES,
  defaultSize,
  getTemplate,
} from '../dist/index.js';
import { above, atLeast, atMost } from './helpers.mjs';

const EXPECTED_IDS = [
  'compact-tanzeelat-pill',
  'compact-tanzeelat-bubble',
  'compact-khasm-badge',
  'compact-ard-khas-stars',
];

describe('Compact promotional retail templates', () => {
  it('ships all 4 compact templates in main catalog', () => {
    assert.deepEqual(
      COMPACT_TEMPLATES.map((t) => t.id),
      EXPECTED_IDS,
    );

    for (const id of EXPECTED_IDS) {
      const found = TEMPLATES.find((t) => t.id === id);
      assert.notEqual(found, undefined);
      assert.equal(getTemplate(id).id, id);
    }
  });

  it('assigns valid default sizes and themes to each compact template', () => {
    for (const template of COMPACT_TEMPLATES) {
      assert.notEqual(STOCK_SIZES[template.defaultSizeId], undefined, `Size for ${template.id}`);
      atLeast(template.themes.length, 3);

      for (const theme of template.themes) {
        assert.ok(theme.id);
        assert.match(theme.accent, /^#[0-9a-f]{6}$/i);
        assert.match(theme.paper, /^#[0-9a-f]{6}$/i);
      }
    }
  });

  it('builds clean elements within bounds for each template and theme', () => {
    for (const template of COMPACT_TEMPLATES) {
      const sizeContext = defaultSize(template);

      for (const theme of template.themes) {
        const build = template.build(sizeContext, theme);
        above(build.elements.length, 4);

        for (const el of build.elements) {
          const { xMm, yMm, wMm, hMm } = el.frame;
          atLeast(xMm, -0.5);
          atLeast(yMm, -0.5);
          atMost(xMm + wMm, sizeContext.widthMm * 1.02);
          atMost(yMm + hMm, sizeContext.heightMm * 1.02);
        }
      }
    }
  });
});
