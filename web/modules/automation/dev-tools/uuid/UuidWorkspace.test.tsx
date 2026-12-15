import { renderToString } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import UuidWorkspace from './UuidWorkspace';
import { UuidGuide } from './UuidGuide';

describe('UuidWorkspace', () => {
  it('renders all five puzzle cards, each titled below the page heading', () => {
    const html = renderToString(<UuidWorkspace />);
    expect(html).toMatch(/class="[^"]*\berp-dev-tools dt-puzzle uuid-app\b/);
    for (const heading of [
      'Mint an identifier',
      'Read its anatomy',
      'Copy any shape',
      'Mint them in bulk',
      'Drop it into code',
    ]) {
      expect(html, `missing card: ${heading}`).toMatch(new RegExp(heading, 'i'));
    }
    // The ERP page owns the only <h1>; card titles stay <h2>.
    expect(html).not.toMatch(/<h1[\s>]/);
    expect(html).toMatch(/<h2[^>]*>Mint an identifier\.<\/h2>/);
  });
});

describe('UuidGuide', () => {
  it('carries every reference section, the FAQ, and the full version table', () => {
    const html = renderToString(<UuidGuide />);
    for (const heading of [
      'How to generate a UUID',
      'UUID versions at a glance',
      'What the anatomy decoder shows',
      'Every output format',
      'Collision odds',
      'Everything runs in your browser',
      'Limits, and what this tool will not do',
      'Frequently asked questions',
    ]) {
      expect(html, `missing guide section: ${heading}`).toContain(heading.replace('&', '&amp;'));
    }
    expect(html).toMatch(/What is the difference between a UUID and a GUID\?/);
    expect(html).toMatch(/2\.71 quintillion/);
    for (const version of ['v1', 'v3', 'v4', 'v5', 'v6', 'v7', 'Nil', 'Max']) {
      expect(html, `version table missing ${version}`).toMatch(new RegExp(`>${version}</th>`));
    }
  });
});
