import { fold, WORD_BREAK } from './navSearch';
import { useMemo } from 'react';
import { LayoutListIcon, ServerCogIcon, Settings2Icon, ShieldCheckIcon } from 'lucide-react';
import { hueForCategory, type ModuleHue, type ModulePage } from '@linearbits/sdk';
import { getAdminUrl } from '@/lib/adminUrl';
import { erpModulePath } from '@erp/erpPaths';
import { useErpBootstrap, useErpCan } from '@erp/hooks/useErpSession';
import { useErpViewerAccess } from '@erp/hooks/useErpViewerAccess';
import { useErpWorkspaces } from '@erp/hooks/useErpWorkspaces';
import type { ErpModuleMenu } from '@erp/kit/moduleMenu';
import {
  filterModulesForProductMode,
  productModeForPathname,
  type ActiveProductMode,
} from '@/lib/navigation/productMode';
import { useAppPathname } from '@/lib/navigation/useAppLocation';
import { ERP_MENU, isErpModuleEnabled } from './moduleMenu';
import { applicationConfiguration } from './applicationConfiguration';
import {
  isErpOnlyHref,
  moduleAppRoot,
  moduleLandingAvailable,
  moduleScreens,
  resolveModuleScreenHref,
  savedScreenAvailable,
} from './screens';

/** A screen inside an app, so a search for "invoices" finds Finance and opens it there. */
export interface LauncherScreen {
  readonly label: string;
  readonly href: string;
  readonly icon?: ErpModuleMenu['icon'] | undefined;
}

/** One tile of the app launcher: an app this viewer can open, and where it opens. */
export interface LauncherApp {
  readonly id: string;
  readonly title: string;
  readonly description?: string | undefined;
  readonly category: string;
  readonly icon: ErpModuleMenu['icon'];
  readonly hue: ModuleHue;
  readonly href: string;
  /** URL trees the app owns; a page under one marks its tile as the current app. */
  readonly roots: readonly string[];
  /** URLs that are the app's only at that exact path (`/learn` is shared by several apps). */
  readonly exact: readonly string[];
  readonly screens: readonly LauncherScreen[];
  readonly screenCount?: number;
}

/** An app the viewer cannot open yet, shown on the Apps page with the way to get it. */
export type LockedLauncherApp = Pick<
  LauncherApp,
  'id' | 'title' | 'description' | 'category' | 'icon' | 'hue'
>;

/** `workspace`: needs a company workspace. `disabled`: switched off in this one. */
export type LauncherLock = 'workspace' | 'disabled';

export interface LauncherViewer {
  readonly can: (permission: string | undefined) => boolean;
  readonly enabled: ReadonlySet<string> | undefined;
  readonly canViewModule: (module: ErpModuleMenu) => boolean;
  readonly canViewPage: (module: ErpModuleMenu, page: ModulePage) => boolean;
  /** Guests get only apps that open natively; `/erp` screens would meet a sign-in wall. */
  readonly isGuest: boolean;
  readonly canOpenAdmin?: boolean | undefined;
  readonly canOpenPlatformAdmin?: boolean | undefined;
  readonly mode?: ActiveProductMode | undefined;
}

export const ADMIN_CATEGORY = 'Administration';

// Learn and Jobs each spread one URL tree over several apps: only the exact page is theirs.
const SHARED_ROOTS: ReadonlySet<string> = new Set(['/learn', '/jobs']);

/** Every app the viewer can open, in registry order, then the consoles they administer. */
export function launcherApps(
  modules: readonly ErpModuleMenu[],
  viewer: LauncherViewer,
): LauncherApp[] {
  const scopedModules = viewer.mode ? filterModulesForProductMode(modules, viewer.mode) : modules;
  const configPaths = new Map(
    viewer.isGuest
      ? []
      : applicationConfiguration(scopedModules, viewer).apps.map((app) => [app.id, app.href]),
  );
  const apps: LauncherApp[] = scopedModules.flatMap((module) => {
    if (!viewer.canViewModule(module) || !isErpModuleEnabled(module, viewer.enabled)) return [];
    const landing = moduleLandingAvailable(module, viewer.can, viewer.enabled, viewer.canViewPage);
    const screens = moduleScreens(module, viewer.can, viewer.enabled, viewer.canViewPage)
      .filter((screen) => !viewer.isGuest || !isErpOnlyHref(screen.href))
      .map((screen) => ({
        label: screen.label,
        href: screen.href,
        icon: screen.page?.icon ?? (screen.surface ? LayoutListIcon : undefined),
      }));
    const href = landing ? resolveModuleScreenHref(module) : screens[0]?.href;
    if (!href || (viewer.isGuest && isErpOnlyHref(href))) return [];
    const screenCount = screens.length + Number(landing);
    const configuration = configPaths.get(module.id);
    if (configuration)
      screens.unshift({ label: 'Configuration', href: configuration, icon: Settings2Icon });
    const appRoot = moduleAppRoot(module);
    const pageHrefs = (module.pages ?? []).flatMap((page) =>
      page.href && viewer.canViewPage(module, page) ? [page.href] : [],
    );
    return [
      {
        id: module.id,
        title: module.title,
        description: module.description,
        category: module.category,
        icon: module.icon,
        hue: hueForCategory(module.category),
        href,
        roots: [
          erpModulePath(module.id),
          ...(appRoot ? [appRoot] : []),
          ...pageHrefs.filter((pageHref) => !SHARED_ROOTS.has(pageHref)),
        ],
        exact: [href, ...pageHrefs.filter((pageHref) => SHARED_ROOTS.has(pageHref))],
        screenCount,
        screens,
      },
    ];
  });
  if (viewer.canOpenAdmin && (!viewer.mode || viewer.mode === 'learn')) {
    apps.push({
      id: 'admin-console',
      title: 'Admin console',
      description: 'Manage content, people and operations',
      category: ADMIN_CATEGORY,
      icon: ShieldCheckIcon,
      hue: 'slate',
      href: getAdminUrl(),
      roots: [getAdminUrl()],
      exact: [],
      screens: [],
    });
  }
  if (viewer.canOpenPlatformAdmin && (!viewer.mode || viewer.mode === 'erp')) {
    apps.push({
      id: 'platform-admin',
      title: 'Platform Admin',
      description: 'Tenants, billing and platform health',
      category: ADMIN_CATEGORY,
      icon: ServerCogIcon,
      hue: 'slate',
      href: getAdminUrl('erp'),
      roots: [getAdminUrl('erp')],
      exact: [],
      screens: [],
    });
  }
  return apps;
}

/**
 * The apps the viewer cannot open yet and why: without an active company
 * workspace, everything a company workspace would add; inside one, the apps its
 * owner switched off.
 */
export function lockedLauncherApps(
  modules: readonly ErpModuleMenu[],
  viewer: Pick<LauncherViewer, 'enabled' | 'canViewModule'> & {
    readonly needsCompanyWorkspace: (module: ErpModuleMenu) => boolean;
    readonly mode?: ActiveProductMode | undefined;
  },
): { readonly reason: LauncherLock; readonly apps: readonly LockedLauncherApp[] } | null {
  const tile = (module: ErpModuleMenu): LockedLauncherApp => ({
    id: module.id,
    title: module.title,
    description: module.description,
    category: module.category,
    icon: module.icon,
    hue: hueForCategory(module.category),
  });
  const scopedModules = viewer.mode ? filterModulesForProductMode(modules, viewer.mode) : modules;
  // Edge functions belongs to the platform catalogue and has no switch in company Settings.
  const companyApps = scopedModules.filter((module) => module.id !== 'edge-functions');
  const needWorkspace = companyApps.filter(viewer.needsCompanyWorkspace);
  if (needWorkspace.length) return { reason: 'workspace', apps: needWorkspace.map(tile) };
  const disabled = companyApps.filter(
    (module) => viewer.canViewModule(module) && !isErpModuleEnabled(module, viewer.enabled),
  );
  return disabled.length ? { reason: 'disabled', apps: disabled.map(tile) } : null;
}

/** Apps under their category headings, in the order the categories first appear. */
export function groupLauncherApps<T extends { readonly category: string }>(
  apps: readonly T[],
): { category: string; apps: T[] }[] {
  const groups = new Map<string, T[]>();
  for (const app of apps) {
    const group = groups.get(app.category);
    if (group) group.push(app);
    else groups.set(app.category, [app]);
  }
  return [...groups].map(([category, grouped]) => ({ category, apps: grouped }));
}

/** The apps with these ids that the viewer can open, in the order the ids are given. */
export function pickLauncherApps(
  apps: readonly LauncherApp[],
  ids: readonly string[],
): LauncherApp[] {
  const byId = new Map(apps.map((app) => [app.id, app]));
  return ids.flatMap((id) => byId.get(id) ?? []);
}

/** A search result: the app, where the result opens, and the screen that matched. */
export interface LauncherMatch {
  readonly app: LauncherApp;
  readonly href: string;
  readonly hint?: string | undefined;
}

/**
 * Apps matching every word of `query`, best first: a title that starts with
 * it, a title word that does, any title match, a screen inside the app (the
 * result then opens that screen), the category, and last the description.
 */
export function searchLauncherApps(apps: readonly LauncherApp[], query: string): LauncherMatch[] {
  const needle = fold(query.trim());
  if (!needle) return apps.map((app) => ({ app, href: app.href }));
  const words = needle.split(/\s+/);
  const has = (text: string | undefined) => {
    const folded = fold(text ?? '');
    return words.every((word) => folded.includes(word));
  };
  const ranked: { match: LauncherMatch; rank: number }[] = [];
  for (const app of apps) {
    const title = fold(app.title);
    const titleWords = title.split(WORD_BREAK);
    if (title.startsWith(needle)) {
      ranked.push({ match: { app, href: app.href }, rank: 0 });
    } else if (words.every((word) => titleWords.some((part) => part.startsWith(word)))) {
      ranked.push({ match: { app, href: app.href }, rank: 1 });
    } else if (has(app.title)) {
      ranked.push({ match: { app, href: app.href }, rank: 2 });
    } else {
      const screen =
        app.screens.find((candidate) => has(candidate.label)) ??
        app.screens.find((candidate) => has(`${app.title} ${candidate.label}`));
      if (screen) ranked.push({ match: { app, href: screen.href, hint: screen.label }, rank: 3 });
      else if (has(app.category)) ranked.push({ match: { app, href: app.href }, rank: 4 });
      else if (has(app.description)) ranked.push({ match: { app, href: app.href }, rank: 5 });
    }
  }
  // Array.prototype.sort is stable: equal ranks keep registry order.
  return ranked.sort((a, b) => a.rank - b.rank).map((entry) => entry.match);
}

function normalizePath(path: string): string {
  const clean = path.split(/[?#]/)[0] ?? '/';
  return clean.length > 1 && clean.endsWith('/') ? clean.slice(0, -1) : clean || '/';
}

/**
 * The app that owns `pathname`, or null on a page that belongs to none (Home,
 * the Apps page). When several claim it, the most specific URL wins.
 */
export function currentLauncherAppId(
  apps: readonly LauncherApp[],
  pathname: string,
): string | null {
  const current = normalizePath(pathname);
  let best: string | null = null;
  let bestScore = 0;
  for (const app of apps) {
    let score = 0;
    // An exact URL outranks a root of the same length.
    if (app.exact.some((href) => current === normalizePath(href))) score = current.length + 0.5;
    for (const root of app.roots) {
      const target = normalizePath(root);
      if (current === target || current.startsWith(`${target}/`)) {
        score = Math.max(score, target.length);
      }
    }
    if (score > bestScore) {
      best = app.id;
      bestScore = score;
    }
  }
  return best;
}

/** The launcher's apps for the signed-in viewer (or guest), from the one module registry. */
export function useLauncherApps(): readonly LauncherApp[] {
  const pathname = useAppPathname();
  const mode = productModeForPathname(pathname);
  const bootstrap = useErpBootstrap();
  const directory = useErpWorkspaces({ background: true });
  const can = useErpCan();
  const viewerAccess = useErpViewerAccess();
  const enabled = bootstrap.data?.enabledModules;
  const canOpenPlatformAdmin =
    !viewerAccess.isGuest && directory.data?.canLaunchPlatformAdmin === true;
  return useMemo(
    () =>
      launcherApps(ERP_MENU, {
        can,
        enabled,
        canViewModule: viewerAccess.canViewModule,
        canViewPage: viewerAccess.canViewPage,
        isGuest: viewerAccess.isGuest,
        canOpenAdmin: viewerAccess.canOpenAdmin,
        canOpenPlatformAdmin,
        mode,
      }),
    [can, enabled, viewerAccess, canOpenPlatformAdmin, mode],
  );
}

/** The apps this viewer cannot open yet, with the reason; null when there are none. */
export function useLockedLauncherApps(): ReturnType<typeof lockedLauncherApps> {
  const pathname = useAppPathname();
  const mode = productModeForPathname(pathname);
  const bootstrap = useErpBootstrap();
  const viewerAccess = useErpViewerAccess();
  const enabled = bootstrap.data?.enabledModules;
  return useMemo(
    () =>
      lockedLauncherApps(ERP_MENU, {
        enabled,
        canViewModule: viewerAccess.canViewModule,
        needsCompanyWorkspace: viewerAccess.needsCompanyWorkspace,
        mode,
      }),
    [enabled, viewerAccess, mode],
  );
}

/** Settings → Apps, where a workspace owner turns apps on; null when the viewer cannot open it. */
export function useAppSettingsPath(): string | null {
  const bootstrap = useErpBootstrap();
  const can = useErpCan();
  const viewerAccess = useErpViewerAccess();
  const enabled = bootstrap.data?.enabledModules;
  const settings = ERP_MENU.find((module) => module.id === 'settings');
  const page = settings?.pages?.find((candidate) => candidate.path === 'apps');
  if (!settings || !page) return null;
  if (!viewerAccess.canViewModule(settings) || !isErpModuleEnabled(settings, enabled)) return null;
  const href = erpModulePath(settings.id, page.path);
  return savedScreenAvailable(settings, href, can, enabled, viewerAccess.canViewPage) ? href : null;
}
