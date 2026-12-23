import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { createAppRuntime } from '@/lib/runtime/createAppRuntime';
import type { AppRuntime } from '@/lib/runtime/appRuntimeTypes';
import {
  PAGE_LABELS,
  PAGE_NAMES,
  bootRedirect,
  isPlainClick,
  matchPage,
  navigateTo,
  normalizeSearch,
  notePage,
  pageFromPathname,
  pageTitle,
  previousPage,
  replaceRoute,
  routeHref,
  setNavigator,
} from './appNavigation';

let runtime: AppRuntime;

beforeEach(() => {
  runtime = createAppRuntime();
});

afterEach(() => {
  setNavigator(null, runtime);
  vi.unstubAllGlobals();
});

describe('pageFromPathname', () => {
  it('maps every studio page under the module root', () => {
    expect(pageFromPathname('/erp/price-tags')).toBe('home');
    expect(pageFromPathname('/erp/price-tags/editor')).toBe('editor');
    expect(pageFromPathname('/erp/price-tags/templates')).toBe('templates');
    expect(pageFromPathname('/erp/price-tags/labels')).toBe('labels');
    expect(pageFromPathname('/erp/price-tags/products')).toBe('products');
    expect(pageFromPathname('/erp/price-tags/export')).toBe('export');
  });

  it('tolerates trailing slashes and nested paths', () => {
    expect(pageFromPathname('/erp/price-tags/editor/')).toBe('editor');
    expect(pageFromPathname('/erp/price-tags/templates/grocery')).toBe('templates');
    expect(pageFromPathname('/erp/price-tags/')).toBe('home');
  });

  it('does not match look-alike prefixes and falls back to home', () => {
    expect(pageFromPathname('/erp/price-tags/editorial')).toBe('home');
    expect(pageFromPathname('/erp/price-tagsx/editor')).toBe('home');
    expect(pageFromPathname('/erp/catalog')).toBe('home');
  });
});

describe('matchPage', () => {
  it("recognises only the studio's routes", () => {
    expect(matchPage('/erp/price-tags')).toBe('home');
    expect(matchPage('/erp/price-tags/templates/')).toBe('templates');
    expect(matchPage('/erp/price-tags/does-not-exist')).toBeNull();
    expect(matchPage('/erp')).toBeNull();
    expect(matchPage('/editor')).toBeNull();
  });

  it('recognises labels only inside the ERP module', () => {
    expect(matchPage('/erp/price-tags/labels')).toBe('labels');
    expect(matchPage('/price-tags/labels')).toBeNull();
  });
});

describe('bootRedirect', () => {
  it('opens the gallery for a bare editor link to a project with no designs', () => {
    expect(bootRedirect('editor', '', 0)).toBe('templates');
    expect(bootRedirect('editor', '?open=bogus', 0)).toBe('templates');
  });

  it('keeps an editor link that asks for a dialog or has designs to show', () => {
    expect(bootRedirect('editor', '?open=import', 0)).toBeNull();
    expect(bootRedirect('editor', '?open=brand', 0)).toBeNull();
    expect(bootRedirect('editor', '', 2)).toBeNull();
    expect(bootRedirect('editor', '?open=bogus', 2)).toBeNull();
  });

  it('leaves the other pages alone', () => {
    expect(bootRedirect('home', '', 0)).toBeNull();
    expect(bootRedirect('templates', '?filter=grocery', 0)).toBeNull();
    expect(bootRedirect('products', '', 0)).toBeNull();
  });
});

describe('routes', () => {
  it('builds canonical ERP paths with optional searches', () => {
    expect(routeHref('home')).toBe('/erp/price-tags');
    expect(routeHref('editor', 'open=import')).toBe('/erp/price-tags/editor?open=import');
    expect(routeHref('templates', '?filter=custom')).toBe(
      '/erp/price-tags/templates?filter=custom',
    );
  });

  it('normalises searches', () => {
    expect(normalizeSearch()).toBe('');
    expect(normalizeSearch(' ? ')).toBe('');
    expect(normalizeSearch('a=1')).toBe('?a=1');
    expect(normalizeSearch('?a=1')).toBe('?a=1');
  });

  it('titles pages, leading with the project in the editor', () => {
    expect(pageTitle('home')).toBe('Dashboard — PriceTag Studio');
    expect(pageTitle('editor', '  Summer sale ')).toBe('Summer sale — PriceTag Studio');
    expect(pageTitle('editor', ' ')).toBe('Studio — PriceTag Studio');
    expect(PAGE_LABELS.home).toBe('Home');
    expect(PAGE_NAMES.export).toBe('Print & export');
  });
});

describe('navigation', () => {
  it('hands studio links to the ERP router', () => {
    vi.stubGlobal('window', {
      location: { pathname: '/erp/price-tags', search: '' },
    });
    const navigate = vi.fn();
    setNavigator(navigate, runtime);
    navigateTo('editor', '?open=brand', runtime);
    replaceRoute('templates', undefined, runtime);
    expect(navigate.mock.calls).toEqual([
      ['/erp/price-tags/editor?open=brand', {}],
      ['/erp/price-tags/templates', { replace: true }],
    ]);
  });

  it('skips a push to the page already showing', () => {
    vi.stubGlobal('window', {
      location: { pathname: '/erp/price-tags/editor', search: '' },
    });
    const navigate = vi.fn();
    setNavigator(navigate, runtime);
    navigateTo('editor', undefined, runtime);
    expect(navigate).not.toHaveBeenCalled();
  });

  it('remembers the page before the current one', () => {
    notePage('editor', runtime);
    notePage('templates', runtime);
    expect(previousPage(runtime)).toBe('editor');
    notePage('templates', runtime);
    expect(previousPage(runtime)).toBe('editor');
  });
});

describe('isPlainClick', () => {
  const click = {
    button: 0,
    metaKey: false,
    ctrlKey: false,
    shiftKey: false,
    altKey: false,
    defaultPrevented: false,
  };

  it('accepts only an unmodified primary click', () => {
    expect(isPlainClick(click)).toBe(true);
    expect(isPlainClick({ ...click, metaKey: true })).toBe(false);
    expect(isPlainClick({ ...click, button: 1 })).toBe(false);
    expect(isPlainClick({ ...click, defaultPrevented: true })).toBe(false);
  });
});
