import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { existsSync, readFileSync } from 'node:fs';
import { ALL_TEMPLATES, defaultSize, getTemplate } from '../dist/index.js';
import { renderLabel, sampleContext } from '../scripts/render.mjs';
import { testPreviewNotices } from '../../check-preview-notices.mjs';

testPreviewNotices(import.meta.url);

const preview = new URL('../preview/', import.meta.url);
const read = (path) => readFileSync(new URL(path, preview), 'utf8');
const svgs = (html) => [...html.matchAll(/<svg [^>]*viewBox="0 0 ([\d.]+) ([\d.]+)"/g)];

describe('gallery pages', () => {
  it('links the gallery assets and initializes each filter as a toggle', () => {
    const index = read('index.html');
    for (const asset of ['style.css', 'refit.js', 'filters.js']) {
      assert.ok(index.includes(`"${asset}"`), asset);
      assert.ok(existsSync(new URL(asset, preview)), asset);
    }
    for (const [, filter, pressed] of index.matchAll(/data-filter="([^"]+)" aria-pressed="([^"]+)"/g)) {
      assert.equal(pressed, String(filter === 'all'), filter);
    }
    assert.equal(
      [...index.matchAll(/data-filter=/g)].length,
      [...index.matchAll(/data-filter="[^"]+" aria-pressed="/g)].length,
    );
  });

  it('links every template from the index, drawn once with its first theme', () => {
    const index = read('index.html');
    for (const template of ALL_TEMPLATES) {
      assert.ok(index.includes(`href="templates/${template.id}.html"`), template.id);
    }
    assert.equal([...index.matchAll(/<li class="card"/g)].length, ALL_TEMPLATES.length);
    assert.equal(svgs(index).length, ALL_TEMPLATES.length);
  });

  it('draws every theme of every template at its default stock', () => {
    for (const template of ALL_TEMPLATES) {
      const html = read(`templates/${template.id}.html`);
      const drawn = svgs(html);
      assert.equal(drawn.length, template.themes.length, template.id);
      const { widthMm, heightMm } = defaultSize(template);
      for (const [, width, height] of drawn) {
        assert.equal(Number(width), Number(widthMm.toFixed(3)), template.id);
        assert.equal(Number(height), Number(heightMm.toFixed(3)), template.id);
      }
      for (const [, target] of html.matchAll(/\b(?:href|src)="([^":#]+)"/g)) {
        assert.ok(
          existsSync(new URL(target, new URL(`templates/${template.id}.html`, preview))),
          target,
        );
      }
    }
  });

  it('writes no unresolved values into the drawings', () => {
    for (const path of ['index.html', ...ALL_TEMPLATES.map(({ id }) => `templates/${id}.html`)]) {
      const html = read(path);
      assert.doesNotMatch(html, /NaN|undefined|\[object Object\]/, path);
    }
  });

  it('keeps every id in a page unique, so inline drawings never share a gradient', () => {
    for (const path of ['index.html', ...ALL_TEMPLATES.map(({ id }) => `templates/${id}.html`)]) {
      const ids = [...read(path).matchAll(/ id="([^"]+)"/g)].map(([, id]) => id);
      assert.equal(new Set(ids).size, ids.length, path);
    }
  });

  it('sets right-to-left copy right to left', () => {
    for (const template of ALL_TEMPLATES.filter((candidate) => candidate.rtl)) {
      assert.match(
        read(`templates/${template.id}.html`),
        /<text [^>]*direction="rtl"/,
        template.id,
      );
    }
  });
});

describe('gallery renderer', () => {
  const draw = (id, product) => {
    const template = getTemplate(id);
    const context = sampleContext(template, new Date('2026-06-01T00:00:00Z'));
    return renderLabel(template, template.themes[0], {
      size: defaultSize(template),
      ...context,
      product: { ...context.product, ...product },
    });
  };

  it('draws the symbology a barcode names, with the value under it', () => {
    assert.match(draw('lbl-thermal-4x6-shipping'), />9400111108997090209897</);
    assert.match(draw('lbl-thermal-30x20-barcode'), />96385074</);
  });

  it('stops on a barcode the app would refuse instead of drawing another', () => {
    assert.throws(
      () => draw('lbl-thermal-50x25-barcode', { barcode: '8001255908049' }),
      /lbl-thermal-50x25-barcode\/lbl-white\/barcode: EAN-13 check digit is wrong/,
    );
    assert.throws(
      () => draw('lbl-thermal-50x25-barcode', { barcode: '9400111108997090209897' }),
      /needs 12 or 13 digits/,
    );
    assert.throws(() => draw('lbl-thermal-50x25-barcode', { barcode: '' }), /value is empty/);
  });

  it('prints the sample product on the classic shelf label', () => {
    const template = getTemplate('shelf-classic');
    const svg = renderLabel(template, template.themes[0], {
      size: defaultSize(template),
      ...sampleContext(template, new Date('2026-06-01T00:00:00Z')),
    });
    assert.match(svg, />Roasted Coffee 250g</);
    assert.match(svg, />185</);
    assert.match(svg, />E£ 740\.00\/kg</);
  });

  it('prints Eastern Arabic digits where a template asks for them', () => {
    const template = getTemplate('arabic-weekly-grocery');
    const svg = renderLabel(template, template.themes[0], {
      size: defaultSize(template),
      ...sampleContext(template),
    });
    assert.match(svg, /[٠-٩]/);
    assert.match(svg, /direction="rtl"/);
  });
});
