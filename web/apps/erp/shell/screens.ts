import { matchNavQuery } from './navSearch';
import { areBackendCodesEnabled, hueForCategory, type ModuleHue } from '@linearbits/sdk';
import { matchPath } from 'react-router-dom';
import { erpModulePath } from '@erp/erpPaths';
import type { ErpScreenRef } from '@erp/hooks/useErpPrefs';
import { humanize } from '@erp/kit/entity';
import type { ErpEntityMenu, ErpModuleMenu, ErpPageMenu } from '@erp/kit/moduleMenu';

export interface ErpScreenEntry<E extends ErpEntityMenu = ErpEntityMenu> {
  readonly to: string;
  readonly href: string;
  readonly label: string;
  readonly module: ErpModuleMenu;
  readonly hue: ModuleHue;
  readonly hint?: string | undefined;
  readonly page?: ErpPageMenu | undefined;
  readonly surface?: E | undefined;
}

/** What a business adds most days, offered first from outside the record's own module. */
export const EVERYDAY_SCREENS: readonly string[] = [
  '/erp/customers/directory',
  '/erp/catalog/products',
  '/erp/purchasing/orders',
  '/erp/finance/expenses',
  '/erp/collaboration/tasks',
  '/erp/support/tickets',
  '/erp/bookings/appointments',
  '/erp/purchasing/suppliers',
  '/erp/hr/employees',
  '/erp/collaboration/projects',
];

type Can = (permission: string | undefined) => boolean;
type CanViewPage = (module: ErpModuleMenu, page: ErpPageMenu) => boolean;

function pageAvailable(
  module: ErpModuleMenu,
  page: ErpPageMenu,
  can: Can,
  enabled: ReadonlySet<string> | undefined,
  canViewPage?: CanViewPage,
): boolean {
  return (
    can(page.permission) &&
    areBackendCodesEnabled(page.backendModules, enabled) &&
    (!canViewPage || canViewPage(module, page))
  );
}

export function moduleLandingAvailable(
  module: ErpModuleMenu,
  can: Can,
  enabled: ReadonlySet<string> | undefined,
  canViewPage?: CanViewPage,
): boolean {
  const landing = module.pages?.find((page) => page.path === '');
  if (landing) return pageAvailable(module, landing, can, enabled, canViewPage);
  // Without a page of its own the landing lists the module's screens: none, and it is a dead end.
  const listed = Boolean(module.pages?.length || module.entities?.length);
  return !listed || moduleScreens(module, can, enabled, canViewPage).length > 0;
}

export function savedScreenAvailable(
  module: ErpModuleMenu,
  pathname: string,
  can: Can,
  enabled: ReadonlySet<string> | undefined,
  canViewPage?: CanViewPage,
): boolean {
  const externalBase = module.basePath && !isErpOnlyHref(module.basePath) ? module.basePath : null;
  if (
    matchPath(erpModulePath(module.id), pathname) ||
    (externalBase && matchPath(externalBase, pathname))
  ) {
    return moduleLandingAvailable(module, can, enabled, canViewPage);
  }
  const page = module.pages?.find(
    (candidate) =>
      candidate.path &&
      (matchPath(erpModulePath(module.id, candidate.path), pathname) ||
        Boolean(externalBase && matchPath(`${externalBase}/${candidate.path}`, pathname))),
  );
  if (page) return pageAvailable(module, page, can, enabled, canViewPage);

  const surface = module.entities?.find((candidate) =>
    matchPath(erpModulePath(module.id, candidate.id), pathname),
  );
  return Boolean(
    surface &&
    can(`${surface.resource}:view`) &&
    areBackendCodesEnabled(surface.backendModules, enabled),
  );
}

/** Where a surface's "New" goes: its own create page, else the form on its table. */
export function screenCreateHref(
  { surface, module, href }: ErpScreenEntry,
  can: Can,
  enabled: ReadonlySet<string> | undefined,
  canViewPage?: CanViewPage,
): string | undefined {
  if (!surface || !can(`${surface.resource}:create`)) return undefined;
  if (!surface.createPage) return surface.allowCreate === true ? `${href}?new=1` : undefined;
  const page = erpModulePath(module.id, surface.createPage);
  const pathname = page.split('?', 1)[0] ?? page;
  return savedScreenAvailable(module, pathname, can, enabled, canViewPage) ? page : undefined;
}

function parentSegments(screen: ErpScreenRef): string[] {
  const pathname = screen.path.split(/[?#]/, 1)[0] ?? '';
  const parts = pathname.split('/').filter(Boolean);
  const start = parts[0] === 'erp' ? 2 : parts[0] === screen.moduleId ? 1 : 0;
  return parts.slice(start, -1);
}

export function savedScreenContext(
  screen: ErpScreenRef,
  peers: readonly ErpScreenRef[],
  moduleTitle: string,
): string | undefined {
  const matches = peers.filter(
    (other) => other.label === screen.label && other.path !== screen.path,
  );
  if (!matches.length) return undefined;

  const parent = parentSegments(screen);
  const others = matches.filter((other) => other.moduleId === screen.moduleId).map(parentSegments);
  const differsAt = parent.findIndex((part, index) =>
    others.some((other) => other[index] !== part),
  );
  return differsAt < 0 ? moduleTitle : parent.slice(differsAt).map(humanize).join(' / ');
}

/** Resolves the browser URL (`href`) for a module landing screen or sub-page. */
export function resolveModuleScreenHref(module: ErpModuleMenu, page?: ErpPageMenu): string {
  if (page?.href) return page.href;
  if (module.basePath && !isErpOnlyHref(module.basePath)) {
    if (!page || page.path === '') return module.basePath;
    if (!page.path.includes(':')) return `${module.basePath}/${page.path}`;
  }
  if (!page) {
    const landingPage = module.pages?.find((p) => p.path === '');
    if (landingPage?.href) return landingPage.href;
    if (module.basePath) return module.basePath;
  }
  return erpModulePath(module.id, page?.path);
}

// Learn is split across several modules, so only Jobs (one module) owns its whole tree.
const DERIVED_APP_ROOTS: ReadonlySet<string> = new Set(['/jobs']);

/** The app URL a module owns outside `/erp`: its `basePath`, else a `/jobs` first page. */
export function moduleAppRoot(module: ErpModuleMenu): string | undefined {
  if (module.basePath && !isErpOnlyHref(module.basePath)) return module.basePath;
  const first = module.pages?.[0]?.href;
  return first && DERIVED_APP_ROOTS.has(first) ? first : undefined;
}

/** True for URLs served by the ERP router, which sends signed-out viewers to a sign-in wall. */
export function isErpOnlyHref(href: string): boolean {
  return href === '/erp' || href.startsWith('/erp/') || href.startsWith('/erp?');
}

/** True when the module's landing screen is a native Learn or Jobs URL rather than an `/erp` screen. */
export function opensOutsideErp(module: ErpModuleMenu): boolean {
  return !isErpOnlyHref(resolveModuleScreenHref(module));
}

/** A module's screens the viewer may open, pages first, then entity surfaces. */
export function moduleScreens<E extends ErpEntityMenu>(
  module: ErpModuleMenu<E>,
  can: Can,
  enabled: ReadonlySet<string> | undefined,
  canViewPage?: CanViewPage,
): ErpScreenEntry<E>[] {
  const hue = hueForCategory(module.category);
  const pages = (module.pages ?? [])
    .filter(
      (page) =>
        page.path !== '' &&
        page.nav !== false &&
        pageAvailable(module, page, can, enabled, canViewPage),
    )
    .map((page) => ({
      to: erpModulePath(module.id, page.path),
      href: resolveModuleScreenHref(module, page),
      label: page.title,
      module,
      hue,
      page,
    }));
  const surfaces = (module.entities ?? [])
    .filter(
      (surface) =>
        can(`${surface.resource}:view`) && areBackendCodesEnabled(surface.backendModules, enabled),
    )
    .map((surface) => ({
      to: erpModulePath(module.id, surface.id),
      href: erpModulePath(module.id, surface.id),
      label: surface.title,
      module,
      hue,
      hint: surface.description,
      surface,
    }));
  return [...pages, ...surfaces];
}

/** Splits a module's screens by optional `group`, preserving first-seen order. */
export function groupScreenEntries<E extends ErpEntityMenu>(
  entries: readonly ErpScreenEntry<E>[],
): { readonly group?: string | undefined; readonly items: ErpScreenEntry<E>[] }[] {
  if (!entries.some((e) => e.page?.group ?? e.surface?.group)) {
    return [{ items: [...entries] }];
  }
  const sections: { group?: string | undefined; items: ErpScreenEntry<E>[] }[] = [];
  const byGroup = new Map<string, ErpScreenEntry<E>[]>();
  for (const entry of entries) {
    const group = entry.page?.group ?? entry.surface?.group;
    if (!group) {
      let ungrouped = sections.find((s) => s.group === undefined);
      if (!ungrouped) {
        ungrouped = { items: [] };
        sections.unshift(ungrouped);
      }
      ungrouped.items.push(entry);
      continue;
    }
    let list = byGroup.get(group);
    if (!list) {
      list = [];
      byGroup.set(group, list);
      sections.push({ group, items: list });
    }
    list.push(entry);
  }
  return sections;
}

/** Whether the viewer can open anything in the module: its landing, or one of its screens. */
export function moduleReachable(
  module: ErpModuleMenu,
  can: Can,
  enabled: ReadonlySet<string> | undefined,
  canViewPage?: CanViewPage,
): boolean {
  return (
    moduleLandingAvailable(module, can, enabled, canViewPage) ||
    moduleScreens(module, can, enabled, canViewPage).length > 0
  );
}

/** Screens whose module or own title contains `query`; a module match lists all its screens. */
export function searchScreens(
  modules: readonly ErpModuleMenu[],
  can: Can,
  enabled: ReadonlySet<string> | undefined,
  query: string,
  canViewPage?: CanViewPage,
): ErpScreenEntry[] {
  const matches = matchNavQuery(query);
  return modules.flatMap((module) => {
    const inModule = matches(module.title, module.category);
    const root: ErpScreenEntry = {
      to: erpModulePath(module.id),
      href: resolveModuleScreenHref(module),
      label: module.title,
      module,
      hue: hueForCategory(module.category),
      hint: module.description,
    };
    const screens = moduleScreens(module, can, enabled, canViewPage).filter(
      (screen) => inModule || matches(module.title, module.category, screen.label),
    );
    return [
      ...(inModule && moduleLandingAvailable(module, can, enabled, canViewPage) ? [root] : []),
      ...screens,
    ];
  });
}
