import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import { TOKEN_MODIFIERS } from '../../lib/tokenModifiers';
import { TokenModifierSheet } from './TokenModifierSheet';

const render = (content: string, variables?: Array<{ key: string; value: string }>) =>
  renderToStaticMarkup(
    createElement(TokenModifierSheet, {
      content,
      variables,
      onAdd: () => undefined,
    }),
  );

describe('TokenModifierSheet', () => {
  it('lists every modifier with its description', () => {
    const html = render('{name}');
    // Closed until opened once; see inspectorPrefs.test.ts for the memory.
    expect(html).toContain('<details class="token-modifiers">');
    expect(html).toContain('<summary');
    for (const help of TOKEN_MODIFIERS) {
      expect(html).toContain(`|${help.snippet}</code>`);
      expect(html).toContain(help.description);
    }
    expect(html).toContain('aria-describedby=');
    expect(html).not.toContain('disabled');
  });

  it('documents the characters an argument cannot hold', () => {
    const html = render('{name}');
    expect(html).toContain('<code>|</code>');
    expect(html).toContain('<code>{</code>');
    expect(html).toContain('<code>}</code>');
  });

  it('disables the buttons until the text has a field', () => {
    const html = render('Just copy {nope|upper}');
    expect(html.match(/disabled=""/g)).toHaveLength(TOKEN_MODIFIERS.length);
    expect(html).toContain('Insert a field first');
  });

  it('counts a project variable as a field', () => {
    const variables = [{ key: 'hotline', value: '19999' }];
    expect(render('Call {hotline}')).toContain('disabled=""');
    expect(render('Call {hotline}', variables)).not.toContain('disabled');
    expect(render('{hotline|plusDays:1}', variables)).toContain(
      '“plusDays” only moves date fields.',
    );
  });

  it('warns about modifiers that are ignored', () => {
    const html = render('{name|uper} {name|truncate:many}');
    expect(html).toContain('token-modifiers__issues');
    expect(html).toContain('“uper” is not a modifier, so it is ignored.');
    expect(html).toContain('“truncate:many” needs a whole number');
    expect(render('{name|upper}')).not.toContain('token-modifiers__issues');
  });
});
