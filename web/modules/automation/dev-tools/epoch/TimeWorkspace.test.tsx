// @vitest-environment happy-dom
import { render } from '@testing-library/react';
import { renderToString } from 'react-dom/server';
import { afterEach, describe, expect, it } from 'vitest';
import { epochKey } from './sidebar-tools';
import TimeWorkspace from './TimeWorkspace';

describe('TimeWorkspace', () => {
  afterEach(() => {
    window.localStorage.clear();
  });

  it('renders the epoch board inside the scoped tool root', () => {
    const html = renderToString(<TimeWorkspace />);
    expect(html).toMatch(/class="[^"]*\berp-dev-tools dt-puzzle epoch-app\b/);
    expect(html).toMatch(/Start with a moment\./);
    expect(html).toMatch(/Command palette \(K\)/);
  });

  it('ignores non-array corrupt zones and recents in localStorage without throwing', () => {
    window.localStorage.setItem(epochKey('epoc-zones'), '{"not":"an-array"}');
    window.localStorage.setItem(epochKey('epoc-recents'), '42');
    expect(() => render(<TimeWorkspace />)).not.toThrow();
  });

  it('keeps the converter card up when a stored recent moment is out of the Date range', () => {
    window.localStorage.setItem(epochKey('epoc-recents'), '[10000000000000000]');
    const { container } = render(<TimeWorkspace />);
    expect(container.textContent).not.toMatch(/Could not show this card/);
  });
});
