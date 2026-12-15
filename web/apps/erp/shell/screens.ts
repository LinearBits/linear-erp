import {
  hueForCategory,
  type EntitySurface,
  type ModuleHue,
  type ModulePage,
  type PlatformModule,
} from '@linearbits/sdk';
import { matchPath } from 'react-router-dom';
import { erpModulePath } from '@erp/erpPaths';
import type { ErpScreenRef } from '@erp/hooks/useErpPrefs';
import { humanize } from '@erp/kit/entity';
import { areBackendCodesEnabled } from './moduleRegistry';

export interface ErpScreenEntry {
  readonly to: string;
  readonly href: string;
  readonly label: string;
  readonly module: PlatformModule;
  readonly hue: ModuleHue;
  readonly hint?: string | undefined;
  readonly page?: ModulePage | undefined;
  readonly surface?: EntitySurface | undefined;
}

type Can = (permission: string | undefined) => boolean;
type CanViewPage = (module: PlatformModule, page: ModulePage) => boolean;

function pageAvailable(
  module: PlatformModule,
  page: ModulePage,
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
  module: PlatformModule,
  can: Can,
  enabled: ReadonlySet<string> | undefined,
  canViewPage?: CanViewPage,
): boolean {
  const landing = module.pages?.find((page) => page.path === '');
  return !landing || pageAvailable(module, landing, can, enabled, canViewPage);
}

export function savedScreenAvailable(
  module: PlatformModule,
  pathname: string,
  can: Can,
  enabled: ReadonlySet<string> | undefined,
  canViewPage?: CanViewPage,
): boolean {
  const externalBase = module.basePath && !isErpOnlyHref(module.basePath) ? module.basePath : null;
  if (matchPath(erpModulePath(module.id), pathname) || (externalBase && matchPath(externalBase, pathname))) {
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
export function resolveModuleScreenHref(module: PlatformModule, page?: ModulePage): string {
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
export function moduleAppRoot(module: PlatformModule): string | undefined {
  if (module.basePath && !isErpOnlyHref(module.basePath)) return module.basePath;
  const first = module.pages?.[0]?.href;
  return first && DERIVED_APP_ROOTS.has(first) ? first : undefined;
}

/** True for URLs served by the ERP router, which sends signed-out viewers to a sign-in wall. */
export function isErpOnlyHref(href: string): boolean {
  return href === '/erp' || href.startsWith('/erp/') || href.startsWith('/erp?');
}

/** True when the module's landing screen is a native Learn or Jobs URL rather than an `/erp` screen. */
export function opensOutsideErp(module: PlatformModule): boolean {
  return !isErpOnlyHref(resolveModuleScreenHref(module));
}

/** A module's screens the viewer may open, pages first, then entity surfaces. */
export function moduleScreens(
  module: PlatformModule,
  can: Can,
  enabled: ReadonlySet<string> | undefined,
  canViewPage?: (module: PlatformModule, page: ModulePage) => boolean,
): ErpScreenEntry[] {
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

function matches(text: string, needle: string): boolean {
  return text.toLowerCase().includes(needle);
}

/** Screens whose module or own title contains `query`; a module match lists all its screens. */
export function searchScreens(
  modules: readonly PlatformModule[],
  can: Can,
  enabled: ReadonlySet<string> | undefined,
  query: string,
  canViewPage?: (module: PlatformModule, page: ModulePage) => boolean,
): ErpScreenEntry[] {
  const needle = query.trim().toLowerCase();
  return modules.flatMap((module) => {
    const inModule = matches(module.title, needle) || matches(module.category, needle);
    const root: ErpScreenEntry = {
      to: erpModulePath(module.id),
      href: resolveModuleScreenHref(module),
      label: module.title,
      module,
      hue: hueForCategory(module.category),
      hint: module.description,
    };
    const screens = moduleScreens(module, can, enabled, canViewPage).filter(
      (screen) => inModule || matches(screen.label, needle),
    );
    return [
      ...((inModule || !needle) && moduleLandingAvailable(module, can, enabled, canViewPage)
        ? [root]
        : []),
      ...screens,
    ];
  });
}
