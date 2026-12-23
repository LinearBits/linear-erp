import { createRuntimeToken, type AppRuntime } from '@/lib/runtime/appRuntimeTypes';
import { currentAppRuntime } from '@/lib/runtime/currentAppRuntime';
import { erpModulePath } from '@erp/erpPaths';
import { parseEditorDeepLink } from '../editor/editorChrome';

const MODULE_PATH = erpModulePath('price-tags');

/** Each page's path below the module root. */
const APP_ROUTES = {
  home: '',
  editor: '/editor',
  templates: '/templates',
  labels: '/labels',
  products: '/products',
  export: '/export',
} as const;

export type AppPage = keyof typeof APP_ROUTES;

const APP_NAME = 'PriceTag Studio';

/** What each page is called in titles, loaders and messages. */
export const PAGE_NAMES: Record<AppPage, string> = {
  home: 'Dashboard',
  templates: 'Templates',
  labels: 'Labels',
  editor: 'Studio',
  products: 'Products',
  export: 'Print & export',
};

/** Short labels; the dashboard's reads Home, like its house icon. */
export const PAGE_LABELS: Record<AppPage, string> = {
  ...PAGE_NAMES,
  home: 'Home',
};

function matchesRoute(path: string, route: string): boolean {
  return path === route || path.startsWith(`${route}/`);
}

/** The page a path belongs to, or null for a path outside the studio. */
export function matchPage(pathname: string): AppPage | null {
  const path = pathname.replace(/\/+$/, '') || '/';
  if (!matchesRoute(path, MODULE_PATH)) return null;
  const rest = path.slice(MODULE_PATH.length) || '';
  for (const page of ['templates', 'labels', 'editor', 'products', 'export'] as const) {
    if (matchesRoute(rest, APP_ROUTES[page])) return page;
  }
  return rest === '' ? 'home' : null;
}

export function pageFromPathname(pathname: string): AppPage {
  return matchPage(pathname) ?? 'home';
}

/**
 * Where a fresh load has to go instead of the page it opened: a project with
 * no designs has nothing to edit, so a bare editor link opens the gallery
 * unless it asks for a dialog.
 */
export function bootRedirect(page: AppPage, search: string, nodeCount: number): AppPage | null {
  if (page === 'editor' && nodeCount === 0 && parseEditorDeepLink(search) === null) {
    return 'templates';
  }
  return null;
}

export function normalizeSearch(search?: string): string {
  const trimmed = (search ?? '').trim();
  if (trimmed === '' || trimmed === '?') return '';
  return trimmed.startsWith('?') ? trimmed : `?${trimmed}`;
}

/** The same app path drives router navigation and browser links. */
export function routeHref(page: AppPage, search?: string): string {
  return `${MODULE_PATH}${APP_ROUTES[page]}${normalizeSearch(search)}`;
}

/** "Dashboard — PriceTag Studio"; the editor leads with the open project. */
export function pageTitle(page: AppPage, projectName?: string): string {
  const name = page === 'editor' ? projectName?.trim() : '';
  return `${name || PAGE_NAMES[page]} — ${APP_NAME}`;
}

type RouterNavigate = (to: string, options?: { replace?: boolean }) => void;

interface AppNavState {
  currentPage: AppPage | null;
  lastPage: AppPage | null;
  routerNavigate: RouterNavigate | null;
}

const APP_NAV_TOKEN = createRuntimeToken<AppNavState>('erp:price-tags:navigation');
const NAVIGATE_EVENT = 'erp:pt-navigate';

interface NavigateEventDetail {
  readonly page: AppPage;
  readonly target: string;
  readonly replace: boolean;
}

function getNavState(runtime: AppRuntime): AppNavState {
  return runtime.get(APP_NAV_TOKEN, () => ({
    currentPage: null,
    lastPage: null,
    routerNavigate: null,
  }));
}

/** Records the studio page now showing; the one before it becomes previousPage(). */
export function notePage(page: AppPage, runtime: AppRuntime = currentAppRuntime()): void {
  const state = getNavState(runtime);
  if (page === state.currentPage) return;
  state.lastPage = state.currentPage;
  state.currentPage = page;
}

/** The studio page the user was on before the current one, if any. */
export function previousPage(runtime: AppRuntime = currentAppRuntime()): AppPage | null {
  return getNavState(runtime).lastPage;
}

/** The ERP router's navigate, registered while a studio page is mounted. */
export function setNavigator(
  next: RouterNavigate | null,
  runtime: AppRuntime = currentAppRuntime(),
): () => void {
  if (runtime) getNavState(runtime).routerNavigate = next;
  if (!next || typeof window === 'undefined' || typeof window.addEventListener !== 'function') {
    return () => undefined;
  }
  const onNavigate = (event: Event) => {
    const detail = (event as CustomEvent<NavigateEventDetail>).detail;
    if (!detail) return;
    notePage(detail.page, runtime);
    next(detail.target, detail.replace ? { replace: true } : {});
    event.preventDefault();
  };
  window.addEventListener(NAVIGATE_EVENT, onNavigate);
  return () => {
    if (getNavState(runtime).routerNavigate === next) {
      getNavState(runtime).routerNavigate = null;
    }
    window.removeEventListener(NAVIGATE_EVENT, onNavigate);
  };
}

function go(
  page: AppPage,
  search: string | undefined,
  replace: boolean,
  runtime: AppRuntime = currentAppRuntime(),
) {
  const here = `${window.location.pathname}${window.location.search}`;
  const target = routeHref(page, search);
  if (!replace && here === target) return;
  notePage(page, runtime);
  const nav = getNavState(runtime).routerNavigate;
  if (nav) {
    nav(target, replace ? { replace: true } : {});
    return;
  }
  if (
    typeof window !== 'undefined' &&
    typeof window.dispatchEvent === 'function' &&
    typeof CustomEvent === 'function'
  ) {
    const event = new CustomEvent<NavigateEventDetail>(NAVIGATE_EVENT, {
      detail: { page, target, replace },
      cancelable: true,
    });
    if (!window.dispatchEvent(event)) return;
  }
  if (replace) window.history.replaceState(window.history.state, '', target);
  else window.history.pushState({}, '', target);
  window.dispatchEvent(new PopStateEvent('popstate'));
}

export function navigateTo(
  page: AppPage,
  search?: string,
  runtime: AppRuntime = currentAppRuntime(),
): void {
  go(page, search, false, runtime);
}

/** Like navigateTo, but replaces the history entry so Back skips it. */
export function replaceRoute(
  page: AppPage,
  search?: string,
  runtime: AppRuntime = currentAppRuntime(),
): void {
  go(page, search, true, runtime);
}

/** True for a plain primary click that the router should handle itself. */
export function isPlainClick(event: {
  button: number;
  metaKey: boolean;
  ctrlKey: boolean;
  shiftKey: boolean;
  altKey: boolean;
  defaultPrevented: boolean;
}): boolean {
  return (
    !event.defaultPrevented &&
    event.button === 0 &&
    !event.metaKey &&
    !event.ctrlKey &&
    !event.shiftKey &&
    !event.altKey
  );
}
