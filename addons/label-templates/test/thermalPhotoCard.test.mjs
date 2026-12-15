import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { LABEL_TEMPLATES, getTemplate } from '../dist/index.js';
import { atLeast } from './helpers.mjs';

describe('thermal photo card', () => {
  it('sits with the 100×150 shipping label and does not seed a pixel image', () => {
    const ids = LABEL_TEMPLATES.map((template) => template.id);
    const photoAt = ids.indexOf('lbl-thermal-100x150-photo');
    const shippingAt = ids.indexOf('lbl-thermal-100x150-shipping');
    atLeast(photoAt, 0);
    assert.equal(photoAt, shippingAt - 1);

    const template = getTemplate('lbl-thermal-100x150-photo');
    assert.equal(template.defaults?.product && 'imageSrc' in template.defaults.product, false);
    const image = template
      .build({ widthMm: 100, heightMm: 150 }, template.themes[0])
      .elements.find((element) => element.type === 'image');
    assert.equal(image && 'src' in image ? image.src : 'missing', '');
  });
});
