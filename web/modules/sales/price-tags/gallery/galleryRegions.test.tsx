// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest';
import TemplatesPage from '../pages/TemplatesPage';

vi.mock('./TemplateDetail', () => ({
  TemplateDetail: () => {
    throw new Error('Preview failed');
  },
}));

beforeAll(() => {
  window.matchMedia ??= ((query: string) => ({
    matches: false,
    media: query,
    onchange: null,
    addEventListener: () => undefined,
    removeEventListener: () => undefined,
    addListener: () => undefined,
    removeListener: () => undefined,
    dispatchEvent: () => false,
  })) as typeof window.matchMedia;
});

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe('template gallery regions', () => {
  it('keeps the gallery working when the template details break', () => {
    vi.spyOn(console, 'error').mockImplementation(() => undefined);
    render(
      <MemoryRouter basename="/erp" initialEntries={['/erp/price-tags/templates']}>
        <TemplatesPage />
      </MemoryRouter>,
    );
    expect(screen.getByText('This template preview can’t be shown.')).toBeTruthy();
    expect(screen.getByRole('searchbox', { name: 'Search templates' })).toBeTruthy();
    expect(screen.getByText('Start with a retail-ready design')).toBeTruthy();
  });

  it('lets a phone close a template sheet that broke, and unlocks the page scroll', () => {
    vi.spyOn(console, 'error').mockImplementation(() => undefined);
    vi.spyOn(window, 'matchMedia').mockImplementation(
      (query: string) =>
        ({
          matches: query === '(max-width: 900px)',
          media: query,
          onchange: null,
          addEventListener: () => undefined,
          removeEventListener: () => undefined,
          addListener: () => undefined,
          removeListener: () => undefined,
          dispatchEvent: () => false,
        }) as MediaQueryList,
    );
    render(
      <MemoryRouter basename="/erp" initialEntries={['/erp/price-tags/templates']}>
        <TemplatesPage />
      </MemoryRouter>,
    );
    const cards = document.querySelectorAll<HTMLButtonElement>('.template-card__select');
    fireEvent.click(cards[1]!);

    const sheet = screen.getByRole('alertdialog', { name: 'Template details couldn’t be opened' });
    expect(sheet).toBeTruthy();
    expect(document.body.style.overflow).toBe('hidden');

    fireEvent.click(within(sheet).getByRole('button', { name: 'Close' }));
    expect(screen.queryByRole('alertdialog')).toBeNull();
    expect(document.body.style.overflow).toBe('');
    expect(screen.getByText('This template preview can’t be shown.')).toBeTruthy();
  });
});
