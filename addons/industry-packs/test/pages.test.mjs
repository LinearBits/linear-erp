import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';
import { catalog } from '../dist/index.js';
import { testPreviewNotices } from '../../check-preview-notices.mjs';

testPreviewNotices(import.meta.url);

const html = readFileSync(new URL('../preview/index.html', import.meta.url), 'utf8');

const esc = (v) =>
  String(v).replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c]);

test('preview/index.html renders every starter pack and bundle cleanly', () => {
  assert.doesNotMatch(html, /NaN|undefined|\[object Object\]/);
  for (const pack of catalog.packs) {
    assert.ok(html.includes(`<code>${pack.id}</code>`), `missing pack ${pack.id}`);
    assert.ok(html.includes(esc(pack.name)), `missing pack name ${pack.name}`);
  }
  for (const bundle of catalog.bundles) {
    assert.ok(html.includes(`<code>${bundle.id}</code>`), `missing bundle ${bundle.id}`);
  }
});
