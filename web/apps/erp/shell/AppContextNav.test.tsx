/**
 * @vitest-environment happy-dom
 */
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { BriefcaseBusinessIcon, Code2Icon, ShieldCheckIcon } from 'lucide-react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { PlatformModule } from '@linearbits/sdk';
import type { LauncherApp } from './launcherApps';

const mocks = vi.hoisted(() => ({
  navigateToAppUrl: vi.fn(),
  apps: [] as LauncherApp[],
  pathname: '/',
  modules: [] as PlatformModule[],
}));

vi.mock('@/lib/navigation/appRoute', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/lib/navigation/appRoute')>();
  return { ...actual, navigateToAppUrl: (url: string) => mocks.navigateToAppUrl(url) };
});

vi.mock('@/lib/navigation/useAppLocation', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/lib/navigation/useAppLocation')>();
  return { ...actual, useAppPathname: () => mocks.pathname };
});

vi.mock('./launcherApps', async (importOriginal) => {
  const actual = await importOriginal<typeof import('./launcherApps')>();
  return { ...actual, useLauncherApps: () => mocks.apps };
});

vi.mock('./moduleMenu', async (importOriginal) => {
  const actual = await importOriginal<typeof import('./moduleMenu')>();
  return {
    ...actual,
    get ERP_MENU() {
      return mocks.modules;
    },
  };
});

const { AppContextIdentity, AppContextSections } = await import('./AppContextNav');
const { appSections, currentSectionHref, resolveAppContext } = await import('./appContext');

const STUDIO: LauncherApp = {
  id: 'learn-studio',
  title: 'Learn Studio',
  description: 'Coding studio and learning dashboard',
  category: 'Learning',
  icon: Code2Icon,
  hue: 'violet',
  href: '/learn/studio',
  roots: ['/erp/learn-studio', '/learn/studio', '/learn/map'],
  exact: ['/learn/studio', '/learn'],
  screens: [
    { label: 'My Learning', href: '/learn' },
    { label: 'Course Map', href: '/learn/map' },
  ],
};
const STUDIO_MODULE = {
  id: 'learn-studio',
  title: 'Learn Studio',
  category: 'Learning',
  icon: Code2Icon,
  pages: [{ path: '', href: '/learn/studio', title: 'Coding Studio' }],
} as unknown as PlatformModule;
const JOBS: LauncherApp = {
  id: 'career-jobs',
  title: 'Jobs',
  category: 'Career',
  icon: BriefcaseBusinessIcon,
  hue: 'sky',
  href: '/jobs',
  roots: ['/erp/career-jobs', '/jobs'],
  exact: ['/jobs'],
  screens: [{ label: 'Applications', href: '/jobs/applications' }],
};
const CONSOLE: LauncherApp = {
  id: 'admin-console',
  title: 'Admin console',
  category: 'Administration',
  icon: ShieldCheckIcon,
  hue: 'slate',
  href: '/admin',
  roots: ['/admin'],
  exact: [],
  screens: [],
};

beforeEach(() => {
  mocks.apps = [STUDIO, JOBS, CONSOLE];
  mocks.modules = [STUDIO_MODULE];
  mocks.pathname = '/learn/map';
  mocks.navigateToAppUrl.mockClear();
});

afterEach(cleanup);

describe('app context', () => {
  it('lists the landing under its page title, then the screens, once each', () => {
    const sections = appSections(
      { ...STUDIO, screens: [...STUDIO.screens, STUDIO.screens[0]!] },
      STUDIO_MODULE,
    );
    expect(sections.map((section) => section.label)).toEqual([
      'Coding Studio',
      'My Learning',
      'Course Map',
    ]);
    expect(appSections(JOBS, undefined)[0]).toMatchObject({
      label: 'Overview',
      href: '/jobs',
    });
  });

  it('opens the deepest section above the page, and a shared tree only exactly', () => {
    const sections = appSections(STUDIO, STUDIO_MODULE);
    expect(currentSectionHref(sections, '/learn/map/arrays/')).toBe('/learn/map');
    expect(currentSectionHref(sections, '/learn/studio')).toBe('/learn/studio');
    expect(currentSectionHref(sections, '/learn')).toBe('/learn');
    expect(currentSectionHref(sections, '/learn/scratch')).toBeNull();
    expect(
      currentSectionHref(
        [{ label: 'Orders', href: '/erp/sales/orders?view=open' }],
        '/erp/sales/orders/42',
      ),
    ).toBe('/erp/sales/orders?view=open');
  });

  it('uses the accessible screen title when it replaces a restricted app landing', () => {
    const sections = appSections({ ...STUDIO, href: '/learn/map' }, STUDIO_MODULE);
    expect(sections).toEqual([
      { label: 'Course Map', href: '/learn/map' },
      { label: 'My Learning', href: '/learn' },
    ]);
  });

  it('belongs to no app on a page no app owns', () => {
    expect(resolveAppContext(mocks.apps, mocks.modules, '/pricing')).toBeNull();
    expect(resolveAppContext(mocks.apps, mocks.modules, '/jobs/applications')).toMatchObject({
      app: { id: 'career-jobs' },
      current: '/jobs/applications',
    });
  });
});

describe('AppContextIdentity', () => {
  it('shows the page label where no app owns the page', () => {
    mocks.pathname = '/pricing';
    const { container } = render(<AppContextIdentity fallbackLabel="Pricing" />);
    expect(container.textContent).toBe('Pricing');
    cleanup();
    expect(render(<AppContextIdentity />).container.textContent).toBe('');
  });

  it('names the app and the open section, and drops the section beside inline tabs', () => {
    render(<AppContextIdentity />);
    expect(screen.getByRole('button').textContent).toContain('Learn Studio/Course Map');
    cleanup();
    render(<AppContextIdentity sectionsInline />);
    expect(screen.getByRole('button').textContent).toBe('Learn Studio');
    cleanup();
    render(<AppContextIdentity sectionsInline pageTitle="Two Sum" />);
    expect(screen.getByRole('button').textContent).toBe('Learn Studio/Two Sum');
  });

  it('drops the sections, marks the open one, and moves there in place', () => {
    render(<AppContextIdentity />);
    const trigger = screen.getByRole('button');
    fireEvent.click(trigger);
    expect(trigger.getAttribute('aria-expanded')).toBe('true');
    const nav = screen.getByRole('navigation', { name: 'Learn Studio sections' });
    expect(trigger.hasAttribute('aria-haspopup')).toBe(false);
    expect(nav.parentElement?.id).toBe(trigger.getAttribute('aria-controls'));
    const links = Array.from(nav.querySelectorAll('a'));
    expect(links.map((link) => link.textContent)).toEqual([
      'Coding Studio',
      'My Learning',
      'Course Map',
    ]);
    expect(links[2]!.getAttribute('aria-current')).toBe('page');
    expect(links[2]?.querySelector('svg')).toBeTruthy();
    expect(document.activeElement).toBe(links[2]);

    fireEvent.keyDown(links[2]!, { key: 'ArrowDown' });
    expect(document.activeElement).toBe(links[0]);

    fireEvent.click(links[1]!, { button: 0 });
    expect(mocks.navigateToAppUrl).toHaveBeenCalledWith('/learn');
    expect(screen.queryByRole('navigation')).toBeNull();
    expect(nav.parentElement?.hasAttribute('inert')).toBe(true);
  });

  it('closes on Escape and hands focus back to the name', () => {
    render(<AppContextIdentity />);
    const trigger = screen.getByRole('button');
    fireEvent.keyDown(trigger, { key: 'ArrowDown' });
    const nav = screen.getByRole('navigation');
    act(() => {
      fireEvent.keyDown(nav, { key: 'Escape' });
    });
    expect(screen.queryByRole('navigation')).toBeNull();
    expect(document.activeElement).toBe(trigger);
  });

  it('scrolls the initially focused section into view inside the menu', () => {
    const rect = vi
      .spyOn(HTMLElement.prototype, 'getBoundingClientRect')
      .mockImplementation(function (this: HTMLElement) {
        if (this.matches('.app-context-menu')) return new DOMRect(8, 44, 200, 120);
        if (this.matches('[aria-current="page"]')) return new DOMRect(8, 170, 200, 36);
        return new DOMRect(8, 8, 200, 30);
      });
    const scrollBy = vi.spyOn(HTMLElement.prototype, 'scrollBy').mockImplementation(() => {});
    try {
      render(<AppContextIdentity />);
      fireEvent.click(screen.getByRole('button'));
      expect(document.activeElement).toBe(screen.getByRole('link', { name: 'Course Map' }));
      expect(scrollBy).toHaveBeenCalledWith({ top: 42 });
      expect(scrollBy.mock.contexts[0]).toBe(screen.getByRole('navigation').parentElement);
    } finally {
      scrollBy.mockRestore();
      rect.mockRestore();
    }
  });

  it('allows Tab between links and returns focus to the trigger when leaving', () => {
    render(<AppContextIdentity />);
    const trigger = screen.getByRole('button');
    fireEvent.click(trigger);
    const links = screen.getAllByRole('link');
    links[0]!.focus();
    expect(fireEvent.keyDown(links[0]!, { key: 'Tab' })).toBe(true);
    expect(screen.getByRole('navigation')).toBeTruthy();
    links.at(-1)!.focus();
    expect(fireEvent.keyDown(links.at(-1)!, { key: 'Tab' })).toBe(false);
    expect(screen.queryByRole('navigation')).toBeNull();
    expect(document.activeElement).toBe(trigger);
  });

  it('filters long section menus, supports keyboard entry and restores the disclosure', () => {
    mocks.apps = [
      {
        ...STUDIO,
        screens: [
          ...STUDIO.screens,
          { label: 'Résumé Studio', href: '/learn/studio/resume' },
          { label: 'My notebooks', href: '/learn/studio/notebooks' },
          { label: 'Bookmarks', href: '/learn/studio/saved' },
        ],
      },
    ];
    render(<AppContextIdentity />);
    const trigger = screen.getByRole('button');
    fireEvent.click(trigger);
    const search = screen.getByRole('searchbox', { name: 'Find a section in Learn Studio' });
    expect(document.activeElement).toBe(search);
    fireEvent.change(search, { target: { value: 'studio resume' } });
    expect(screen.getAllByRole('link')).toHaveLength(1);
    fireEvent.keyDown(search, { key: 'ArrowDown' });
    const result = screen.getByRole('link', { name: 'Résumé Studio' });
    expect(document.activeElement).toBe(result);
    fireEvent.keyDown(result, { key: 'Escape' });
    expect(document.activeElement).toBe(search);
    expect(screen.getAllByRole('link')).toHaveLength(6);
    fireEvent.change(search, { target: { value: 'does not exist' } });
    fireEvent.keyDown(search, { key: 'Enter' });
    expect(screen.getByText('No matching sections')).toBeTruthy();
    expect(mocks.navigateToAppUrl).not.toHaveBeenCalled();
    fireEvent.keyDown(search, { key: 'Escape' });
    fireEvent.keyDown(search, { key: 'Escape' });
    expect(document.activeElement).toBe(trigger);
    fireEvent.click(trigger);
    const reopened = screen.getByRole('searchbox');
    fireEvent.change(reopened, { target: { value: 'bookmarks' } });
    fireEvent.keyDown(reopened, { key: 'Enter' });
    expect(mocks.navigateToAppUrl).toHaveBeenCalledWith('/learn/studio/saved');
  });

  it('is a plain link to an app with a single section', () => {
    mocks.pathname = '/admin';
    render(<AppContextIdentity />);
    const link = screen.getByRole('link');
    expect(link.getAttribute('href')).toBe('/admin');
    expect(screen.queryByRole('button')).toBeNull();
  });
});

describe('AppContextSections', () => {
  const tools = [
    { label: 'My Scratch', href: '/learn/scratch' },
    { label: 'Learning Analytics', href: '/learn/analytics' },
    { label: 'Certifications', href: '/learn/certifications' },
  ];
  const studio = {
    ...STUDIO,
    roots: [...STUDIO.roots, ...tools.map((tool) => tool.href)],
    screens: [...STUDIO.screens, ...tools],
  };
  const practice: LauncherApp = {
    ...STUDIO,
    id: 'learn-practice',
    title: 'Practice & Dojo',
    href: '/learn/plans',
    roots: ['/learn/plans'],
    exact: [],
    screens: [],
  };

  it('puts Practice immediately before My Tools and highlights the current tool', () => {
    mocks.apps = [studio, practice];
    mocks.pathname = '/learn/analytics';
    render(<AppContextSections />);
    const link = screen.getByRole('link', { name: 'Practice' });
    const trigger = screen.getByRole('button', { name: 'My Tools' });
    expect(link.closest('li')?.nextElementSibling).toBe(trigger.closest('li'));
    expect(link.getAttribute('href')).toBe('/learn/plans');
    expect(trigger.getAttribute('aria-current')).toBe('true');
    expect(screen.queryByRole('link', { name: 'My Scratch' })).toBeNull();

    fireEvent.keyDown(trigger, { key: 'ArrowDown' });
    const menu = screen.getByRole('navigation', { name: 'My Tools' });
    expect(Array.from(menu.querySelectorAll('a'), (item) => item.textContent)).toEqual(
      tools.map((tool) => tool.label),
    );
    const current = screen.getByRole('link', { name: 'Learning Analytics', current: 'page' });
    expect(document.activeElement).toBe(current);
    fireEvent.keyDown(current, { key: 'Escape' });
    expect(document.activeElement).toBe(trigger);
    fireEvent.click(trigger);
    fireEvent.click(screen.getByRole('link', { name: 'Certifications' }));
    expect(mocks.navigateToAppUrl).toHaveBeenCalledWith('/learn/certifications');
    expect(trigger.getAttribute('aria-expanded')).toBe('false');
    fireEvent.click(link);
    expect(mocks.navigateToAppUrl).toHaveBeenCalledWith('/learn/plans');
  });

  it('omits unavailable tools and does not link Practice to a fallback landing', () => {
    mocks.apps = [
      { ...studio, screens: [...STUDIO.screens, tools[0]!] },
      { ...practice, href: '/learn/dojo' },
    ];
    render(<AppContextSections />);
    expect(screen.queryByRole('link', { name: 'Practice' })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'My Tools' }));
    expect(screen.getByRole('link', { name: 'My Scratch' })).toBeTruthy();
    expect(screen.queryByRole('link', { name: 'Learning Analytics' })).toBeNull();
    expect(screen.queryByRole('link', { name: 'Certifications' })).toBeNull();
  });

  it('keeps Practice and each tool directly accessible in the compact app menu', () => {
    mocks.apps = [studio, practice];
    render(<AppContextIdentity />);
    fireEvent.click(screen.getByRole('button'));
    expect(
      screen
        .getAllByRole('link')
        .slice(-4)
        .map((link) => link.textContent),
    ).toEqual(['Practice', ...tools.map((tool) => tool.label)]);
  });

  it('draws the sections as tabs with the open one current', () => {
    render(<AppContextSections />);
    const tabs = screen.getAllByRole('link');
    expect(tabs.map((tab) => tab.textContent)).toEqual([
      'Coding Studio',
      'My Learning',
      'Course Map',
    ]);
    expect(tabs[2]!.getAttribute('aria-current')).toBe('page');
    fireEvent.click(tabs[0]!, { button: 0 });
    expect(mocks.navigateToAppUrl).toHaveBeenCalledWith('/learn/studio');
  });

  it('renders nothing for an app with one section or a page with no app', () => {
    mocks.pathname = '/admin';
    expect(render(<AppContextSections />).container.innerHTML).toBe('');
    cleanup();
    mocks.pathname = '/pricing';
    expect(render(<AppContextSections />).container.innerHTML).toBe('');
  });

  it('scrolls a clipped active tab into view in a right-to-left layout', () => {
    const rect = vi
      .spyOn(HTMLElement.prototype, 'getBoundingClientRect')
      .mockImplementation(function (this: HTMLElement) {
        return this.matches('ul') ? new DOMRect(8, 0, 200, 30) : new DOMRect(-24, 0, 42, 30);
      });
    const scrollBy = vi.spyOn(HTMLElement.prototype, 'scrollBy').mockImplementation(() => {});
    try {
      render(
        <div dir="rtl">
          <AppContextSections />
        </div>,
      );
      expect(scrollBy).toHaveBeenCalledWith({ left: -48 });
    } finally {
      scrollBy.mockRestore();
      rect.mockRestore();
    }
  });
});
