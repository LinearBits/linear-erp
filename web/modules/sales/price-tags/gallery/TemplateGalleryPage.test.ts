import { createElement, isValidElement, type ReactElement, type ReactNode } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { afterAll, beforeAll, beforeEach, describe, expect, it } from 'vitest';
import { createAppRuntime } from '@/lib/runtime/createAppRuntime';
import type { AppRuntime } from '@/lib/runtime/appRuntimeTypes';
import { RuntimeProvider } from '@/lib/runtime/RuntimeContext';
import { formatDate, formatDateTime } from '@erp/kit/format';
import { navigateTo, replaceRoute } from '../components/app/appNavigation';
import { TEMPLATES, LABEL_TEMPLATES, getTemplate } from '@linearbits/label-templates';
import { emptyDoc } from '../store/defaults';
import { useProjectStore } from '../store/projectStore';
import { MemoryStorage } from '../test/memoryStorage';
import { CustomTemplateCard, SizeChooser, TemplateGalleryPage } from './TemplateGalleryPage';
import { TemplateDetail } from './TemplateDetail';

const events = new EventTarget();
const location = { pathname: '/', search: '', hash: '' };
const media = { phone: false };
const history = {
  state: null as unknown,
  pushState: (state: unknown, title: string, url: string) => {
    history.state = state;
    go(state, title, url);
  },
  replaceState: (state: unknown, title: string, url: string) => {
    history.state = state;
    go(state, title, url);
  },
};
function go(_state: unknown, _title: string, url: string) {
  const next = new URL(url, 'http://localhost');
  location.pathname = next.pathname;
  location.search = next.search;
}

beforeAll(() => {
  (globalThis as { window?: unknown }).window = {
    location,
    history,
    localStorage: new MemoryStorage(),
    matchMedia: () => ({
      matches: media.phone,
      addEventListener: () => undefined,
      removeEventListener: () => undefined,
    }),
    addEventListener: events.addEventListener.bind(events),
    removeEventListener: events.removeEventListener.bind(events),
    dispatchEvent: events.dispatchEvent.bind(events),
  };
  (globalThis as { PopStateEvent?: unknown }).PopStateEvent = class extends Event {};
});

afterAll(() => {
  delete (globalThis as { window?: unknown }).window;
  delete (globalThis as { PopStateEvent?: unknown }).PopStateEvent;
});

let runtime: AppRuntime;

beforeEach(() => {
  runtime = createAppRuntime();
  media.phone = false;
});

const noop = () => undefined;

function render(banner?: ReactNode, mode?: 'templates' | 'labels'): string {
  return renderToStaticMarkup(
    createElement(RuntimeProvider, {
      runtime,
      children: createElement(TemplateGalleryPage, {
        banner,
        mode,
        onBackToEditor: noop,
        onUseTemplate: noop,
      }),
    }),
  );
}

describe('gallery header', () => {
  it('offers Back to studio only when the studio opened the gallery', () => {
    replaceRoute('home', undefined, runtime);
    navigateTo('templates', undefined, runtime);
    expect(render()).not.toContain('Back to studio');

    navigateTo('editor', undefined, runtime);
    navigateTo('templates', undefined, runtime);
    expect(render()).toContain('Back to studio');
  });
});

describe('gallery tooltips', () => {
  it('gives icon controls the shared tooltip, keeping names as native titles', () => {
    navigateTo('editor', undefined, runtime);
    navigateTo('templates', undefined, runtime);
    const html = render();
    expect(html).toMatch(
      /aria-label="Favourite [^"]+" data-tip="Add to favourites" data-tip-shortcut="F" aria-keyshortcuts="F"/,
    );
    expect(html).toMatch(/aria-label="Back to studio"(?: tabindex="0")? data-tip="Back to studio"/);
    expect(html).toContain('data-tip="Comfortable — larger previews"');
    expect(html).toContain('data-tip="Compact — more templates per row"');
    expect(html).not.toMatch(/<button[^>]*title=/);
    expect(html).toMatch(/<span class="template-card__name" dir="auto" title=/);
    // The header actions: the New design button.
    expect(html).toContain('data-tip="New design — start from a template"');
    expect(html).not.toMatch(/<a[^>]*title=/);
  });
});

describe('tab conflict banner', () => {
  it('sits right under the header', () => {
    navigateTo('templates');
    const html = render(createElement('div', { className: 'tab-conflict' }, 'Changed elsewhere'));
    expect(html).toMatch(
      /<\/a><\/div><\/div><div class="tab-conflict">Changed elsewhere<\/div><section/,
    );
    expect(html).toContain('aria-label="Template gallery"');
    expect(html).not.toContain('<main');
  });
});

describe('template deep links on a phone', () => {
  const linked = TEMPLATES[3];

  it("open the linked template's detail sheet", () => {
    media.phone = true;
    navigateTo('templates', `?template=${linked!.id}`);
    const html = render();
    expect(html).toContain('class="template-detail is-open"');
    expect(html).toContain('aria-modal="true"');
  });

  it('keep the sheet closed without a link, on desktop, or for an unknown id', () => {
    media.phone = true;
    navigateTo('templates');
    expect(render()).not.toContain('template-detail is-open');

    navigateTo('templates', '?template=no-such-template');
    expect(render()).not.toContain('template-detail is-open');

    media.phone = false;
    navigateTo('templates', `?template=${linked!.id}`);
    const desktop = render();
    expect(desktop).not.toContain('template-detail is-open');
    expect(desktop).not.toContain('aria-modal="true"');
  });

  it('stay closed on a reload of a gallery the user only filtered', () => {
    media.phone = true;
    navigateTo('templates', `?filter=sale&template=${linked!.id}`);
    // What the gallery records once it has shown this entry with no sheet.
    history.state = { templateSheet: false };
    expect(render()).not.toContain('template-detail is-open');

    history.state = { templateSheet: true };
    expect(render()).toContain('class="template-detail is-open"');
  });
});

describe('saved template card', () => {
  const card = (confirming: boolean, createdAt = '2026-09-01T10:00:00.000Z') =>
    renderToStaticMarkup(
      createElement(CustomTemplateCard, {
        template: {
          id: 'custom-1',
          name: 'Weekend shelf tag',
          createdAt,
          size: { widthMm: 60, heightMm: 30, sizeId: null },
          data: {
            name: 'Weekend shelf tag',
            templateId: null,
            size: { widthMm: 60, heightMm: 30, sizeId: null },
            productId: null,
            background: { fill: '#ffffff' },
            elements: [],
          },
        },
        settings: emptyDoc().settings,
        confirming,
        tabbable: true,
        hintId: 'hint',
        previewBox: { width: 200, height: 150 },
        registerRef: noop,
        onGridKeyDown: noop,
        onFocusItem: noop,
        onInsert: noop,
        onAskDelete: noop,
        onCancelDelete: noop,
        onConfirmDelete: noop,
      }),
    );

  it('confirms with the shared solid danger button', () => {
    expect(card(true)).toMatch(
      /<button(?: tabindex="0")? type="button" class="button button--small button--primary button--danger">Delete<\/button>/,
    );
  });

  it('dates the save without the year, with the full time as its tooltip', () => {
    const at = '2026-09-01T10:00:00.000Z';
    expect(card(false)).toContain(
      `Saved <time dateTime="${at}" title="${formatDateTime(at)}">${formatDate(at, { year: false })}</time>`,
    );
  });

  it('says "Saved template" when the save time cannot be read', () => {
    const html = card(false, 'not a date');
    expect(html).toContain('<span class="template-card__sub">Saved template</span>');
    expect(html).not.toContain('<time');
  });
});

describe("custom size below the layout's minimum", () => {
  const burst = getTemplate('promo-burst');
  const tooNarrow = { sizeId: 'custom', customWidthMm: 40, customHeightMm: 90 };

  it('says so first, and both fields point at the hint', () => {
    const html = renderToStaticMarkup(
      createElement(SizeChooser, {
        template: burst,
        choice: tooNarrow,
        onChange: noop,
      }),
    );
    const hint = html.match(
      /<p id="([^"]+)" class="template-detail__hint is-warning">([^<]+)<\/p>/,
    );
    expect(hint?.[2]).toBe('This layout needs at least 60 × 30 mm — we&#x27;ll use 60 × 90 mm.');
    const described = [...html.matchAll(/<input[^>]*>/g)].map(
      (input) => input[0].match(/aria-describedby="([^"]+)"/)?.[1],
    );
    expect(described).toEqual([hint?.[1], hint?.[1]]);
  });

  type Props = {
    children?: ReactNode | undefined;
    className?: string | undefined;
    onChange?: ((choice: unknown) => void) | undefined;
    onClick?: (() => void) | undefined;
  };

  function find(
    node: ReactNode,
    match: (element: ReactElement<Props>) => boolean,
  ): ReactElement<Props> | null {
    if (Array.isArray(node)) {
      for (const child of node) {
        const found = find(child, match);
        if (found) return found;
      }
      return null;
    }
    if (!isValidElement<Props>(node)) return null;
    if (match(node)) return node;
    if (node.type === TemplateDetail) {
      return find(TemplateDetail(node.props as Parameters<typeof TemplateDetail>[0]), match);
    }
    return find(node.props.children, match);
  }

  it('makes the design at the size the preview shows', async () => {
    navigateTo('templates', `?template=${burst.id}`);
    useProjectStore.getState().loadDoc(emptyDoc('Sizes'));
    let step = 0;
    const Probe = () => {
      const page = TemplateGalleryPage({
        onBackToEditor: noop,
        onUseTemplate: noop,
      });
      step += 1;
      if (step === 1) {
        find(page, (element) => element.type === SizeChooser)?.props.onChange?.(tooNarrow);
      } else if (step === 2) {
        const preview = find(
          page,
          (element) => element.props.className === 'template-detail__dims',
        );
        expect(preview?.props.children).toBe('60 × 90 mm');
        find(
          page,
          (element) => element.props.className === 'button button--primary template-detail__use',
        )?.props.onClick?.();
      }
      return null;
    };
    renderToStaticMarkup(createElement(Probe));
    expect(step).toBeGreaterThan(1);
    await vi.waitFor(() =>
      expect(useProjectStore.getState().nodes.at(-1)?.data.size).toMatchObject({
        widthMm: 60,
        heightMm: 90,
        sizeId: null,
      }),
    );
  });
});

describe('Labels and template separation', () => {
  it('shows only retail templates and no label templates in templates mode', () => {
    navigateTo('templates');
    const html = render(undefined, 'templates');
    expect(html).toContain('Start with a retail-ready design');
    expect(html).not.toContain('Label printer library');
    expect(html).not.toContain('Label Printers');
    expect(html).toContain('Grocery');
    expect(html).toContain('Clothing');
    // Verify standard template is present and label template is not
    expect(html).toContain('Shelf Classic');
    expect(html).not.toContain('Small Price Sticker');
  });

  it('shows only label templates in labels mode', () => {
    navigateTo('labels');
    const html = render(undefined, 'labels');
    expect(html).toContain('Label printer library');
    expect(html).toContain('Print-ready labels for roll and thermal printers');
    expect(html).toContain('Shipping');
    expect(html).toContain('Brother DK');
    expect(html).toContain('Thermal Rolls');
    // Verify label template is present and general templates are not
    expect(html).toContain(LABEL_TEMPLATES[0]!.name);
    expect(html).not.toContain('Shelf Classic');
    expect(html).not.toContain('My templates');
  });
});
