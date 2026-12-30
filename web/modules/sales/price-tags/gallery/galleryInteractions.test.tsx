// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { LABEL_CATEGORIES, TEMPLATE_CATEGORIES } from '@linearbits/label-templates';
import LabelsPage from '../pages/LabelsPage';
import TemplatesPage from '../pages/TemplatesPage';
import { emptyDoc } from '../store/defaults';
import { useProjectStore } from '../store/projectStore';
import { TemplateGalleryPage } from './TemplateGalleryPage';

function screenWidth(phone: boolean) {
  window.matchMedia = ((query: string) => ({
    matches: phone && query === '(max-width: 900px)',
    media: query,
    onchange: null,
    addEventListener: () => undefined,
    removeEventListener: () => undefined,
    addListener: () => undefined,
    removeListener: () => undefined,
    dispatchEvent: () => false,
  })) as typeof window.matchMedia;
}

function renderGallery(mode: 'templates' | 'labels' = 'templates') {
  const Page = mode === 'labels' ? LabelsPage : TemplatesPage;
  return render(
    <MemoryRouter basename="/erp" initialEntries={[`/erp/price-tags/${mode}`]}>
      <Page />
    </MemoryRouter>,
  );
}

const pill = (name: RegExp) => screen.getByRole('button', { name });
const openSheet = () => document.querySelector('.template-detail.is-open');

beforeEach(() => {
  window.localStorage.clear();
  screenWidth(false);
  useProjectStore.getState().loadDoc(emptyDoc('Gallery test'));
});

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe('using a template', () => {
  it('adds the design once when the button is pressed again before the editor opens', async () => {
    // The route keeps the gallery on screen while the editor's code is still loading.
    const openEditor = vi.fn();
    render(
      <TemplateGalleryPage
        mode="templates"
        banner={null}
        onBackToEditor={() => undefined}
        onUseTemplate={openEditor}
      />,
    );
    const use = screen.getByRole('button', { name: /Use this template/ });

    fireEvent.click(use);
    fireEvent.click(use);

    await waitFor(() => expect(openEditor).toHaveBeenCalledTimes(1));
    expect(useProjectStore.getState().nodes).toHaveLength(1);
  });
});

describe('template details on a phone', () => {
  it('stay closed after the last favorite is removed and another filter is chosen', () => {
    screenWidth(true);
    renderGallery();
    const favouriteInSheet = () =>
      within(document.querySelector<HTMLElement>('.template-detail')!).getByRole('button', {
        name: /^Favorite /,
      });

    fireEvent.click(document.querySelector<HTMLButtonElement>('.template-card__select')!);
    expect(openSheet()).not.toBeNull();
    fireEvent.click(favouriteInSheet());
    fireEvent.click(screen.getByRole('button', { name: 'Close details' }));

    fireEvent.click(pill(/^Favorites, /));
    fireEvent.click(document.querySelector<HTMLButtonElement>('.template-card__select')!);
    expect(openSheet()).not.toBeNull();
    fireEvent.click(favouriteInSheet());
    expect(openSheet()).toBeNull();

    fireEvent.click(pill(/^All, /));
    expect(document.querySelector('.template-detail')).not.toBeNull();
    expect(openSheet()).toBeNull();
  });
});

describe('filter pills', () => {
  it('copies the current catalog view and restores filters on browser history changes', async () => {
    const path = '/erp/price-tags/labels';
    window.history.replaceState({}, '', `${path}?new=1`);
    try {
      renderGallery('labels');
      const sort = screen.getByLabelText('Template order');
      fireEvent.change(sort, { target: { value: 'size' } });
      fireEvent.change(screen.getByLabelText('Default template orientation'), {
        target: { value: 'portrait' },
      });
      const write = vi.spyOn(navigator.clipboard, 'writeText').mockResolvedValue(undefined);
      fireEvent.click(screen.getByRole('button', { name: 'Copy gallery link' }));
      await waitFor(() => expect(screen.getByText('Link copied')).toBeTruthy());
      const link = new URL(write.mock.calls[0]![0]);
      expect(link.searchParams.get('shape')).toBe('portrait');
      expect(link.searchParams.get('order')).toBe('size');
      expect(link.searchParams.has('new')).toBe(false);
      window.history.replaceState({}, '', `${path}?order=name`);
      fireEvent(window, new PopStateEvent('popstate'));
      expect(sort).toHaveProperty('value', 'name');
      expect(screen.getByLabelText('Default template orientation')).toHaveProperty('value', '');
    } finally {
      window.history.replaceState({}, '', '/');
    }
  });

  it.each(['templates', 'labels'] as const)(
    'keeps %s filter focus in the strip without changing selection on arrow keys',
    (mode) => {
      screenWidth(true);
      renderGallery(mode);
      const strip = screen.getByRole('group', { name: `Filter ${mode}` });
      const buttons = within(strip).getAllByRole('button');
      const first = buttons[0]!;
      const last = buttons.at(-1)!;
      first.focus();
      fireEvent.keyDown(first, { key: 'End' });
      expect(document.activeElement).toBe(last);
      expect(first.getAttribute('aria-pressed')).toBe('true');
      fireEvent.keyDown(last, { key: 'Home' });
      expect(document.activeElement).toBe(first);
      fireEvent.keyDown(first, { key: 'ArrowRight' });
      expect(document.activeElement).toBe(buttons[1]);
      fireEvent.click(buttons[1]!);
      expect(buttons[1]!.getAttribute('aria-pressed')).toBe('true');
      strip.style.direction = 'rtl';
      fireEvent.keyDown(buttons[1]!, { key: 'ArrowRight' });
      expect(document.activeElement).toBe(first);
    },
  );

  it.each([
    ['templates', TEMPLATE_CATEGORIES],
    ['labels', LABEL_CATEGORIES],
  ] as const)('name each %s category as its pill shows it', (mode, categories) => {
    renderGallery(mode);
    for (const category of categories) {
      const shown = screen.getByText(category.name, { selector: '.template-gallery__pill span' });
      expect(shown.closest('button')!.getAttribute('aria-label')).toMatch(
        new RegExp(`^${category.name.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}, `),
      );
    }
  });
});
