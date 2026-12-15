import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { AD_TEMPLATES, defaultSize, getTemplate } from '../dist/index.js';
import { atLeast, atMost, itEach } from './helpers.mjs';

function expectValidBuild(template, theme, widthMm, heightMm) {
  const built = template.build({ widthMm, heightMm }, theme);
  assert.equal(
    built.elements.some((element) => element.type === 'image'),
    true,
  );
  assert.equal(
    built.elements.some((element) => element.type === 'price'),
    true,
  );
  assert.equal(new Set(built.elements.map((element) => element.id)).size, built.elements.length);

  for (const element of built.elements) {
    atLeast(element.frame.xMm, 0);
    atLeast(element.frame.yMm, 0);
    atMost(element.frame.xMm + element.frame.wMm, widthMm);
    atMost(element.frame.yMm + element.frame.hMm, heightMm);
  }
}

const THEME_CASES = AD_TEMPLATES.flatMap((template) =>
  template.themes.map((theme) => ({ template, theme })),
);

describe('retail ad templates', () => {
  it('keeps the classic shelf template as the fallback for legacy designs', () => {
    assert.equal(getTemplate(null).id, 'shelf-classic');
    assert.equal(getTemplate('missing-template').id, 'shelf-classic');
  });

  itEach(THEME_CASES)(
    'builds $template.name / $theme.name inside its artboard',
    ({ template, theme }) => {
      const size = defaultSize(template);
      expectValidBuild(template, theme, size.widthMm, size.heightMm);
    },
  );

  itEach(AD_TEMPLATES)('adapts $name to a wide custom artboard', (template) => {
    expectValidBuild(template, template.themes[0], 320, 90);
  });
});
