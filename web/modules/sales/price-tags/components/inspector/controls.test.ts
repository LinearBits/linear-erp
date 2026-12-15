import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import { InspectorHeader, Segmented, ToggleRow } from './controls';

describe('InspectorHeader', () => {
  it('exposes the full name of a clipped title as a tooltip', () => {
    const name = 'Extra virgin olive oil, cold pressed, family size 2 L';
    const html = renderToStaticMarkup(
      createElement(InspectorHeader, {
        icon: null,
        name,
        placeholder: 'Untitled',
        nameLabel: 'Name',
      }),
    );
    expect(html).toContain(`title="${name}"`);
  });

  it('lets a renamable name set its own direction', () => {
    const html = renderToStaticMarkup(
      createElement(InspectorHeader, {
        icon: null,
        name: 'السعر',
        placeholder: 'Untitled',
        nameLabel: 'Element name',
        onRename: () => {},
      }),
    );
    expect(html).toMatch(/<input type="text" class="inspector-name" dir="auto"/);
  });
});

describe('Segmented', () => {
  it('tags an option label that is in another language', () => {
    const html = renderToStaticMarkup(
      createElement(Segmented, {
        options: [
          { value: 'en', label: 'English' },
          { value: 'ar', label: 'العربية', lang: 'ar' },
        ],
        value: 'en',
        onChange: () => {},
      }),
    );
    expect(html).toContain('lang="ar">العربية</button>');
    expect(html.match(/lang=/g)).toHaveLength(1);
  });
});

describe('ToggleRow', () => {
  it('draws the shared switch track right after its switch input', () => {
    const html = renderToStaticMarkup(
      createElement(ToggleRow, {
        label: 'Bold',
        checked: false,
        onChange: () => {},
      }),
    );
    expect(html).toMatch(
      /<input type="checkbox" role="switch" class="toggle-row__input"[^>]*\/><span class="switch" aria-hidden="true"><\/span>/,
    );
  });

  it('names the switch by its label alone and describes it with the hint', () => {
    const html = renderToStaticMarkup(
      createElement(ToggleRow, {
        label: 'Bold',
        hint: 'Heavier strokes',
        checked: false,
        onChange: () => {},
      }),
    );
    const labelId = /<span id="([^"]+)" class="toggle-row__label">Bold<\/span>/.exec(html)?.[1];
    const hintId = /<span id="([^"]+)" class="toggle-row__hint">Heavier strokes<\/span>/.exec(
      html,
    )?.[1];
    expect(labelId).toBeTruthy();
    expect(hintId).toBeTruthy();
    expect(html).toContain(`aria-labelledby="${labelId}" aria-describedby="${hintId}"`);
  });

  it('leaves the description off without a hint', () => {
    const html = renderToStaticMarkup(
      createElement(ToggleRow, { label: 'Bold', checked: true, onChange: () => {} }),
    );
    expect(html).not.toContain('aria-describedby');
  });
});
