import { ArrowLeftIcon, HistoryIcon, XIcon } from 'lucide-react';
import { popoverMenuItemClass } from '@linearbits/design/ui/popoverMenu';
import { hueForCategory } from '@linearbits/sdk';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { isPlainLeftClick } from '@/lib/navigation/plainLeftClick';
import { useAppPathname } from '@/lib/navigation/useAppLocation';
import { isModuleInProductMode } from '@/lib/navigation/productMode';
import { erpPrefsScopeKey, useErpPrefs } from '@erp/hooks/useErpPrefs';
import { useErpBootstrap, useErpCan, useErpSession } from '@erp/hooks/useErpSession';
import { useErpViewerAccess } from '@erp/hooks/useErpViewerAccess';
import { ERP_PATHS } from '@erp/erpPaths';
import { ERP_MENU, isErpModuleEnabled } from './moduleMenu';
import { resolveModuleScreenHref, savedScreenAvailable, savedScreenContext } from './screens';

export function normalizePath(path: string): string {
  const clean = path.split(/[?#]/)[0] ?? '/';
  if (clean.length > 1 && clean.endsWith('/')) return clean.slice(0, -1);
  return clean || '/';
}

const ROOT_ROUTE_PREFIXES = [
  '/erp',
  '/learn',
  '/jobs',
  '/admin',
  '/ext',
  '/plans',
  '/home',
  '/profile',
  '/account',
];

function resolveSavedHref(rawPath: string): string {
  if (!rawPath.startsWith('/')) return rawPath;
  if (rawPath === '/') return '/erp';
  if (
    ROOT_ROUTE_PREFIXES.some((prefix) => rawPath === prefix || rawPath.startsWith(`${prefix}/`))
  ) {
    return rawPath;
  }
  return `/erp${rawPath}`;
}

export function useSavedScreens(kind: 'pinned' | 'recents') {
  const session = useErpSession();
  const bootstrap = useErpBootstrap();
  const can = useErpCan();
  const viewer = useErpViewerAccess();
  const prefs = useErpPrefs();
  const current = normalizePath(useAppPathname());
  const scopeKey = erpPrefsScopeKey(session.status === 'ready' ? session.selection.tenantId : null);
  const enabled = bootstrap.data?.enabledModules;
  const excluded = new Set<string>();
  if (kind === 'recents') {
    excluded.add(current);
    excluded.add(ERP_PATHS.workspace);
    excluded.add(ERP_PATHS.home);
    for (const pin of prefs.pinned[scopeKey] ?? [])
      excluded.add(normalizePath(resolveSavedHref(pin.path)));
  }
  const entries = (prefs[kind][scopeKey] ?? []).flatMap((screen) => {
    const href = resolveSavedHref(screen.path);
    const path = normalizePath(href);
    if (viewer.isGuest || !href.startsWith('/') || href.startsWith('//') || excluded.has(path))
      return [];
    const module = ERP_MENU.find(
      (m) => m.id === screen.moduleId && isModuleInProductMode(m, 'erp'),
    );
    if (!module || !isErpModuleEnabled(module, enabled) || !viewer.canViewModule(module)) return [];
    if (!savedScreenAvailable(module, path, can, enabled, viewer.canViewPage)) return [];
    excluded.add(path);
    const page = module.pages?.find(
      (entry) => normalizePath(resolveModuleScreenHref(module, entry)) === path,
    );
    return [{ screen, href, module, icon: page?.icon ?? module.icon }];
  });
  const peers = entries.map((entry) => entry.screen);
  return {
    scopeKey,
    entries: entries.map((entry) => ({
      ...entry,
      context: savedScreenContext(entry.screen, peers, entry.module.title),
    })),
  };
}

export function ErpScreenHistory({
  onSelect,
  onClose,
  onBack,
}: {
  readonly onSelect: (href: string) => void;
  readonly onClose: () => void;
  readonly onBack?: (() => void) | undefined;
}) {
  const { entries } = useSavedScreens('recents');
  const Action = onBack ? ArrowLeftIcon : XIcon;
  return (
    <>
      <div className="mb-1 flex min-h-8 items-center gap-2 border-b border-border-muted ps-2 pe-1 pb-1">
        <HistoryIcon aria-hidden="true" className="size-4 text-ink3" />
        <h2 className={cn(chromeText.xs, 'flex-1 font-semibold text-ink')}>Recent screens</h2>
        {(onBack || entries.length === 0) && (
          <button
            type="button"
            tabIndex={0}
            role="menuitem"
            aria-label={onBack ? 'Back to workspace actions' : 'Close recent screens'}
            onClick={onBack ?? onClose}
            className={cn(
              focusRing,
              'grid size-8 place-items-center rounded text-ink3 hover:bg-panel2 hover:text-ink pointer-coarse:size-11',
            )}
          >
            <Action aria-hidden="true" className="size-4 rtl:-scale-x-100" />
          </button>
        )}
      </div>
      {entries.length === 0 ? (
        <p role="status" className={cn(chromeText.xs, 'px-3 py-4 text-ink2')}>
          Screens you visit in this workspace will appear here.
        </p>
      ) : (
        entries.map(({ screen, href, module, icon: Icon, context }) => (
          <a
            href={href}
            role="menuitem"
            key={href}
            tabIndex={0}
            onClick={(event) => {
              if (!isPlainLeftClick(event)) return;
              event.preventDefault();
              onSelect(href);
            }}
            className={cn(popoverMenuItemClass(), 'gap-2.5 rounded py-2 no-underline')}
          >
            <span
              aria-hidden="true"
              data-erp-hue={hueForCategory(module.category)}
              className="erp-chip size-7 shrink-0"
            >
              <Icon className="size-4" />
            </span>
            <span className="min-w-0 flex-1">
              <span className={cn(chromeText.sm, 'block truncate font-medium text-ink')}>
                {screen.label}
              </span>
              <span className={cn(chromeText.xs, 'block truncate text-ink3')}>
                {context ?? (screen.label === module.title ? module.category : module.title)}
              </span>
            </span>
          </a>
        ))
      )}
    </>
  );
}
