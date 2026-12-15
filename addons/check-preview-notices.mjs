import assert from 'node:assert/strict';
import { readdirSync, readFileSync } from 'node:fs';
import { test } from 'node:test';

export function testPreviewNotices(testUrl) {
  test('every preview links to the matching add-on license and attribution', () => {
    const preview = new URL('../preview/', testUrl);
    const pages = readdirSync(preview, { recursive: true }).filter((file) => file.endsWith('.html'));
    assert.ok(pages.includes('index.html'));
    for (const name of ['LICENSE', 'NOTICE']) {
      const expected = readFileSync(new URL(`../${name}`, preview));
      assert.deepEqual(readFileSync(new URL(`${name}.txt`, preview)), expected);
    }
    for (const page of pages) {
      const html = readFileSync(new URL(page, preview), 'utf8');
      const root = page === 'index.html' ? '' : '../';
      for (const name of ['LICENSE', 'NOTICE']) {
        assert.ok(html.includes(`href="${root}${name}.txt"`), `${page}: missing ${name}`);
      }
    }
  });
}
