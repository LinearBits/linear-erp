import { LayoutDashboardIcon } from 'lucide-react';
import type { ErpModuleMenu } from '@erp/kit/moduleMenu';
import { currentLauncherAppId, type LauncherApp, type LauncherScreen } from './launcherApps';

/** One destination inside the app the viewer is in: its landing first, then its screens. */
export type AppSection = LauncherScreen;

/** The app that owns the current page, its sections, and which section is open. */
export interface AppContext {
  readonly app: LauncherApp;
  readonly tabs: readonly AppSection[];
  readonly tools: readonly AppSection[];
  /** The open section's href, or null on a page of the app that no section names. */
  readonly current: string | null;
}

// Several apps share these trees (`/learn/map` is not My Learning), so they match only exactly.
const EXACT_ONLY: ReadonlySet<string> = new Set(['/', '/learn', '/jobs', '/erp']);
const STUDIO_TOOLS = new Set(['/learn/scratch', '/learn/analytics', '/learn/certifications']);

function cleanPath(href: string): string {
  const path = href.split(/[?#]/)[0] ?? '/';
  return path.length > 1 && path.endsWith('/') ? path.slice(0, -1) : path || '/';
}

/** The app's landing under its own page title, then every screen, without repeats. */
export function appSections(
  app: LauncherApp,
  module: ErpModuleMenu | undefined,
): readonly AppSection[] {
  const landingScreen = app.screens.find((section) => section.href === app.href);
  const landingPage = module?.pages?.find((page) => page.path === '');
  const landing = landingScreen ?? {
    label: landingPage?.title ?? 'Overview',
    href: app.href,
    icon: landingPage?.icon ?? LayoutDashboardIcon,
  };
  const seen = new Set<string>();
  return [landing, ...app.screens].filter((section) => {
    if (seen.has(section.href)) return false;
    seen.add(section.href);
    return true;
  });
}

/** The section `pathname` is in: an exact URL first, else the deepest section above it. */
export function currentSectionHref(
  sections: readonly AppSection[],
  pathname: string,
): string | null {
  const current = cleanPath(pathname);
  let best: string | null = null;
  let bestScore = 0;
  for (const section of sections) {
    const target = cleanPath(section.href);
    let score = 0;
    if (current === target) score = target.length + 0.5;
    else if (!EXACT_ONLY.has(target) && current.startsWith(`${target}/`)) score = target.length;
    if (score > bestScore) {
      best = section.href;
      bestScore = score;
    }
  }
  return best;
}

/** The app context for `pathname`, or null on a page no app owns (Home, Apps, marketing). */
export function resolveAppContext(
  apps: readonly LauncherApp[],
  modules: readonly ErpModuleMenu[],
  pathname: string,
): AppContext | null {
  const id = currentLauncherAppId(apps, pathname);
  const app = id ? apps.find((candidate) => candidate.id === id) : undefined;
  if (!app) return null;
  const sections = appSections(
    app,
    modules.find((module) => module.id === app.id),
  );
  const current = currentSectionHref(sections, pathname);
  if (app.id !== 'learn-studio') return { app, tabs: sections, tools: [], current };

  const tabs = sections.filter((section) => !STUDIO_TOOLS.has(section.href));
  const tools = sections.filter((section) => STUDIO_TOOLS.has(section.href));
  // A restricted Practice app may land on another screen, such as Dojo.
  const practice = apps.find(
    (entry) => entry.id === 'learn-practice' && entry.href === '/learn/plans',
  );
  if (practice) tabs.push({ href: practice.href, label: 'Practice', icon: practice.icon });
  return { app, tabs, tools, current };
}
