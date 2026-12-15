import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';
import { locale } from '../dist/index.js';
import { testPreviewNotices } from '../../check-preview-notices.mjs';

testPreviewNotices(import.meta.url);

const html = readFileSync(new URL('../preview/index.html', import.meta.url), 'utf8');

test('preview/index.html renders every account, posting symbol, tax rule, and payroll bracket', () => {
  assert.doesNotMatch(html, /NaN|undefined|\[object Object\]/);
  for (const account of locale.accounts) {
    assert.ok(html.includes(`<code>${account.code}</code>`), `missing account ${account.code}`);
    assert.ok(html.includes(account.nameAr), `missing Arabic name for ${account.code}`);
  }
  for (const { symbol } of locale.postingAccounts) {
    assert.ok(html.includes(`<code>${symbol}</code>`), `missing posting symbol ${symbol}`);
  }
  for (const zone of locale.taxZones) {
    assert.ok(html.includes(`<code>${zone.id}</code>`), `missing tax zone ${zone.id}`);
    for (const rule of zone.rules) {
      assert.ok(html.includes(`<code>${rule.code}</code>`), `missing tax rule ${rule.code}`);
    }
  }
  for (const bracket of locale.payrollBrackets) {
    assert.ok(html.includes(bracket.name), `missing payroll bracket ${bracket.name}`);
  }
});
