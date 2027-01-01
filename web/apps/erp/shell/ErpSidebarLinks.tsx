import { useSyncExternalStore, type ComponentProps, type ReactNode } from 'react';
import {
  ClockIcon,
  KeyboardIcon,
  LockIcon,
  PinIcon,
  ServerCogIcon,
  ShieldCheckIcon,
  XIcon,
  type LucideIcon,
} from 'lucide-react';
import {
  chromeText,
  cn,
  focusRing,
  SidebarGroup,
  SidebarRowIcon,
  SidebarRowLabel,
  sidebarRowClass,
  SidebarTooltip,
} from '@linearbits/sdk/ui';
import { getAdminUrl } from '@/lib/adminUrl';
import { subscribeAppLocation } from '@/lib/navigation/useAppLocation';
import { erpModulePath } from '@erp/erpPaths';
import { hueForCategory } from '@linearbits/sdk';
import { CHORD_HINT_DELAY_MS, chordHint, ERP_NAV_CHORDS } from '@erp/kit/navChords';
import {
  erpPrefsScopeKey,
  updateErpPrefs,
  useErpPrefs,
  withPinToggled,
} from '@erp/hooks/useErpPrefs';
import { getErpWsConnected, subscribeErpWsStatus } from '@erp/hooks/erpEvents';
import { useErpBootstrap, useErpCan, useErpCompany, useErpSession } from '@erp/hooks/useErpSession';
import { useErpViewerAccess } from '@erp/hooks/useErpViewerAccess';
import { useErpCurrentWorkspace } from '@erp/hooks/useErpWorkspaces';
import { sessionRoleNames } from '@erp/kit/roleAccess';
import type { ErpModuleMenu } from '@erp/kit/moduleMenu';
import { isModuleInProductMode } from '@/lib/navigation/productMode';
import { ERP_MENU, isErpModuleEnabled } from './moduleMenu';
import {
  moduleAppRoot,
  moduleScreens,
  resolveModuleScreenHref,
  savedScreenAvailable,
  savedScreenContext,
} from './screens';

function normalizePath(path: string): string {
  const clean = path.split(/[?#]/)[0] ?? '/';
  if (clean.length > 1 && clean.endsWith('/')) return clean.slice(0, -1);
  return clean || '/';
}

function isHrefActive(currentPath: string, href: string, exact = false): boolean {
  const cur = normalizePath(currentPath);
  const target = normalizePath(href);
  if (cur === target) return true;
  if (exact) return false;
  return target !== '/' && target !== '/erp' && cur.startsWith(`${target}/`);
}

export function isModuleOpen(
  module: ErpModuleMenu,
  currentPath: string,
  can: (p: string | undefined) => boolean,
  enabled: ReadonlySet<string> | undefined,
  canViewPage: (m: ErpModuleMenu, p: NonNullable<ErpModuleMenu['pages']>[number]) => boolean,
): boolean {
  const erpRoot = erpModulePath(module.id);
  if (isHrefActive(currentPath, erpRoot)) return true;
  const appRoot = moduleAppRoot(module);
  if (appRoot && isHrefActive(currentPath, appRoot)) return true;
  for (const page of module.pages ?? []) {
    if (!page.href || !canViewPage(module, page)) continue;
    // `/learn` exact so sub-routes (/learn/map, /learn/plans) highlight their own modules.
    const exact = page.href === '/learn' || page.href === '/jobs';
    if (isHrefActive(currentPath, page.href, exact)) return true;
  }
  const screens = moduleScreens(module, can, enabled, canViewPage);
  return screens.some((s) => isHrefActive(currentPath, s.href, s.href === '/jobs'));
}

export function UnifiedLink({
  href,
  alias,
  aliases,
  exact = false,
  isActive,
  context = false,
  collapsed = false,
  nested = false,
  hue,
  title,
  className,
  onSelect,
  children,
}: {
  readonly href: string;
  readonly alias?: string | undefined;
  readonly aliases?: readonly string[] | undefined;
  readonly exact?: boolean | undefined;
  readonly isActive?: ((pathname: string, search: string) => boolean) | undefined;
  readonly context?: boolean | undefined;
  readonly collapsed?: boolean | undefined;
  readonly nested?: boolean | undefined;
  readonly hue?: string | undefined;
  readonly title?: string | undefined;
  readonly className?: string | undefined;
  readonly onSelect: (href: string) => void;
  readonly children: ReactNode;
}) {
  const currentLocation = useSyncExternalStore(
    subscribeAppLocation,
    () => `${window.location.pathname}${window.location.search}`,
    () => '/',
  );
  const qIdx = currentLocation.indexOf('?');
  const currentPath = qIdx >= 0 ? currentLocation.slice(0, qIdx) : currentLocation;
  const currentSearch = qIdx >= 0 ? currentLocation.slice(qIdx) : '';
  const active = isActive
    ? isActive(currentPath, currentSearch)
    : isHrefActive(currentPath, href, exact) ||
      Boolean(alias && isHrefActive(currentPath, alias, exact)) ||
      Boolean(aliases?.some((candidate) => isHrefActive(currentPath, candidate, exact)));
  return (
    <a
      href={href}
      data-erp-hue={hue}
      title={title}
      aria-current={active ? 'page' : undefined}
      data-context={context && !active ? '' : undefined}
      onClick={(event) => {
        if (
          !event.metaKey &&
          !event.ctrlKey &&
          !event.shiftKey &&
          !event.altKey &&
          event.button === 0
        ) {
          event.preventDefault();
          onSelect(href);
        }
      }}
      className={cn(sidebarRowClass({ collapsed, nested }), className)}
    >
      {children}
    </a>
  );
}

/** Rows nested under an open parent, joined by a hairline. */
export const RAIL_SUBLIST =
  'mt-0.5 mb-1 ms-4 flex flex-col gap-0.5 border-s border-border-default ps-2';

/** One top-level sidebar destination: tooltip, `g` hint, icon, and label. */
export function RailLink({
  label,
  icon,
  chord,
  collapsed,
  showTooltips = collapsed,
  locked = false,
  ...link
}: Omit<ComponentProps<typeof UnifiedLink>, 'children' | 'nested'> & {
  readonly label: string;
  readonly icon: LucideIcon;
  /** Letter pressed after `g` to open this destination. */
  readonly chord?: string | undefined;
  readonly collapsed: boolean;
  readonly showTooltips?: boolean | undefined;
  /** The viewer's plan lacks this page: it opens on its upgrade screen. */
  readonly locked?: boolean | undefined;
}) {
  const hint = chordHint(chord);
  return (
    <SidebarTooltip
      label={label}
      shortcut={hint}
      enabled={showTooltips}
      expandedDelayMs={hint && CHORD_HINT_DELAY_MS}
    >
      <UnifiedLink {...link} collapsed={collapsed}>
        <SidebarRowIcon icon={icon} />
        <SidebarRowLabel collapsed={collapsed}>{label}</SidebarRowLabel>
        {locked ? (
          <>
            {collapsed ? null : (
              <LockIcon aria-hidden="true" className="ms-auto size-3 shrink-0 text-ink3" />
            )}
            <span className="sr-only"> (locked)</span>
          </>
        ) : null}
      </UnifiedLink>
    </SidebarTooltip>
  );
}

/** Admin console for Learn admins, and the ERP platform tab for platform operators. */
export function AdminLinks({
  collapsed,
  showTooltips = collapsed,
  showConsole,
  showPlatform,
  onSelect,
}: {
  readonly collapsed: boolean;
  readonly showTooltips?: boolean | undefined;
  readonly showConsole: boolean;
  readonly showPlatform: boolean;
  readonly onSelect: (href: string) => void;
}) {
  const platformHref = getAdminUrl('erp');
  if (!showConsole && !showPlatform) return null;
  if (!showConsole) {
    return (
      <RailLink
        label="Platform Admin"
        icon={ServerCogIcon}
        href={platformHref}
        hue="indigo"
        collapsed={collapsed}
        showTooltips={showTooltips}
        onSelect={onSelect}
      />
    );
  }
  return (
    <>
      <RailLink
        label="Admin console"
        icon={ShieldCheckIcon}
        href={getAdminUrl()}
        hue="indigo"
        collapsed={collapsed}
        showTooltips={showTooltips}
        onSelect={onSelect}
      />
      {showPlatform && !collapsed && (
        <ul className={RAIL_SUBLIST}>
          <li>
            <UnifiedLink href={platformHref} exact nested hue="indigo" onSelect={onSelect}>
              <span className="truncate">ERP platform</span>
            </UnifiedLink>
          </li>
        </ul>
      )}
    </>
  );
}

export function LearnSectionSlot({ children }: { readonly children: ReactNode }) {
  return (
    <div data-erp-learn-section="" className="mt-0.5">
      {children}
    </div>
  );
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

function resolvePinnedHref(rawPath: string): string {
  if (!rawPath.startsWith('/')) return rawPath;
  if (rawPath === '/') return '/erp';
  if (
    ROOT_ROUTE_PREFIXES.some((prefix) => rawPath === prefix || rawPath.startsWith(`${prefix}/`))
  ) {
    return rawPath;
  }
  return `/erp${rawPath}`;
}

export function PinnedScreens({
  collapsed,
  showTooltips = collapsed,
  onSelect,
}: {
  readonly collapsed: boolean;
  readonly showTooltips?: boolean | undefined;
  readonly onSelect: (href: string) => void;
}) {
  const session = useErpSession();
  const bootstrap = useErpBootstrap();
  const can = useErpCan();
  const viewerAccess = useErpViewerAccess();
  const prefs = useErpPrefs();
  const enabled = bootstrap.data?.enabledModules;
  const scopeKey = erpPrefsScopeKey(session.status === 'ready' ? session.selection.tenantId : null);
  const pinned = (prefs.pinned[scopeKey] ?? []).filter((screen) => {
    const mod = ERP_MENU.find((m) => m.id === screen.moduleId && isModuleInProductMode(m, 'erp'));
    if (!mod || !isErpModuleEnabled(mod, enabled) || !viewerAccess.canViewModule(mod)) return false;
    if (!bootstrap.data) return true;
    const pathname = resolvePinnedHref(screen.path).split(/[?#]/, 1)[0] ?? '';
    return savedScreenAvailable(mod, pathname, can, enabled, viewerAccess.canViewPage);
  });
  if (pinned.length === 0) return null;
  return (
    <SidebarGroup label="Pinned" icon={PinIcon} collapsed={collapsed}>
      <ul className="flex flex-col gap-0.5" aria-label="Pinned screens">
        {pinned.map((screen) => {
          const module = ERP_MENU.find((m) => m.id === screen.moduleId);
          if (!module) return null;
          const href = resolvePinnedHref(screen.path);
          const context = savedScreenContext(screen, pinned, module.title);
          const label = context ? `${screen.label} · ${context}` : screen.label;
          return (
            <li key={screen.path} className="erp-rail__pinned-row group/pin relative">
              <SidebarTooltip label={label} enabled={showTooltips}>
                <UnifiedLink
                  href={href}
                  exact
                  hue={hueForCategory(module.category)}
                  title={!collapsed && context ? label : undefined}
                  onSelect={onSelect}
                  collapsed={collapsed}
                  className={collapsed ? undefined : 'pe-7'}
                >
                  <SidebarRowIcon icon={module.icon} />
                  {collapsed ? (
                    <span className="sr-only">{label}</span>
                  ) : context ? (
                    <span className="min-w-0 py-1 wrap-anywhere">
                      {screen.label}
                      <span className={cn(chromeText.xs, 'block text-ink3')}>{context}</span>
                    </span>
                  ) : (
                    <span className="truncate">{screen.label}</span>
                  )}
                </UnifiedLink>
              </SidebarTooltip>
              {!collapsed && (
                <button
                  tabIndex={0}
                  type="button"
                  aria-label={`Unpin ${label}`}
                  onClick={() => updateErpPrefs((p) => withPinToggled(p, scopeKey, screen))}
                  className={cn(
                    focusRing,
                    'erp-rail__unpin grid place-items-center rounded text-ink3 opacity-0 group-hover/pin:opacity-100 hover:text-ink focus-visible:opacity-100',
                  )}
                >
                  <XIcon aria-hidden="true" className="size-3" />
                </button>
              )}
            </li>
          );
        })}
      </ul>
    </SidebarGroup>
  );
}

export function RecentScreens({
  collapsed,
  showTooltips = collapsed,
  onSelect,
}: {
  readonly collapsed: boolean;
  readonly showTooltips?: boolean | undefined;
  readonly onSelect: (href: string) => void;
}) {
  const session = useErpSession();
  const bootstrap = useErpBootstrap();
  const can = useErpCan();
  const viewerAccess = useErpViewerAccess();
  const prefs = useErpPrefs();
  const currentPath = useSyncExternalStore(
    subscribeAppLocation,
    () => normalizePath(window.location.pathname),
    () => '/',
  );
  if (collapsed) return null;
  const enabled = bootstrap.data?.enabledModules;
  const scopeKey = erpPrefsScopeKey(session.status === 'ready' ? session.selection.tenantId : null);
  const pinnedHrefs = new Set(
    (prefs.pinned[scopeKey] ?? []).map((screen) => normalizePath(resolvePinnedHref(screen.path))),
  );
  const seenHrefs = new Set<string>();
  const recents = (prefs.recents[scopeKey] ?? [])
    .filter((screen) => {
      const href = normalizePath(resolvePinnedHref(screen.path));
      if (pinnedHrefs.has(href) || seenHrefs.has(href) || href === currentPath) return false;
      const mod = ERP_MENU.find((m) => m.id === screen.moduleId && isModuleInProductMode(m, 'erp'));
      if (!mod || !isErpModuleEnabled(mod, enabled) || !viewerAccess.canViewModule(mod))
        return false;
      if (!bootstrap.data) {
        seenHrefs.add(href);
        return true;
      }
      const allowed = savedScreenAvailable(mod, href, can, enabled, viewerAccess.canViewPage);
      if (allowed) seenHrefs.add(href);
      return allowed;
    })
    .slice(0, 4);
  if (recents.length === 0) return null;

  return (
    <SidebarGroup label="Recent" icon={ClockIcon} collapsed={false}>
      <ul className="flex flex-col gap-0.5" aria-label="Recent screens">
        {recents.map((screen) => {
          const module = ERP_MENU.find((m) => m.id === screen.moduleId);
          if (!module) return null;
          const href = resolvePinnedHref(screen.path);
          const context = savedScreenContext(screen, recents, module.title);
          const label = context ? `${screen.label} · ${context}` : screen.label;
          return (
            <li key={screen.path}>
              <SidebarTooltip label={label} enabled={showTooltips}>
                <UnifiedLink
                  href={href}
                  exact
                  hue={hueForCategory(module.category)}
                  title={context ? label : undefined}
                  onSelect={onSelect}
                >
                  <SidebarRowIcon icon={module.icon} />
                  <span className="min-w-0 flex-1 truncate">{screen.label}</span>
                </UnifiedLink>
              </SidebarTooltip>
            </li>
          );
        })}
      </ul>
    </SidebarGroup>
  );
}

/**
 * Quiet bottom-of-rail dock showing the viewer's active workspace role and a
 * clickable `g` chord trigger so keyboard navigation is discoverable.
 */
export function ErpRailPulse() {
  const session = useErpSession();
  const bootstrap = useErpBootstrap();
  const workspace = useErpCurrentWorkspace();
  const activeCompany = useErpCompany();
  const wsConnected = useSyncExternalStore(subscribeErpWsStatus, getErpWsConnected, () => true);
  const isReady = session.status === 'ready';
  const roles = isReady
    ? sessionRoleNames(bootstrap.data?.roles, bootstrap.data?.role ?? workspace?.role)
    : [];
  const companySummary =
    isReady && activeCompany
      ? workspace?.companies.find((company) => company.id === activeCompany.id)
      : undefined;
  const metaParts = [roles[0] ?? 'Workspace', companySummary?.currency].filter(Boolean);
  const metaLabel = metaParts.join(' · ');
  const triggerJump = () => {
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'g', bubbles: true }));
  };

  return (
    <div className="flex items-center justify-between gap-2 text-xs text-ink3">
      <span className="flex min-w-0 items-center gap-1.5" title={metaLabel}>
        {isReady ? (
          <span
            aria-label={wsConnected ? 'Live sync connected' : 'Live sync reconnecting'}
            title={wsConnected ? 'Live sync connected' : 'Reconnecting live updates…'}
            className={cn(
              'size-1.5 shrink-0 rounded-full',
              wsConnected ? 'bg-ok' : 'bg-warn animate-pulse motion-reduce:animate-none',
            )}
          />
        ) : null}
        <span className="min-w-0 truncate font-medium text-foreground-light">{metaLabel}</span>
      </span>
      <button
        type="button"
        tabIndex={0}
        onClick={triggerJump}
        aria-label="Open keyboard jump hints"
        title="Press g to jump between modules"
        className={cn(
          focusRing,
          'inline-flex shrink-0 items-center gap-1 rounded-[var(--radius)] border border-border-muted bg-surface-100 px-1.5 py-0.5 text-xs font-medium text-foreground-light transition-colors hover:border-border-control-hover hover:bg-surface-200 hover:text-ink pointer-coarse:hidden',
        )}
      >
        <KeyboardIcon aria-hidden="true" className="size-3 shrink-0" />
        <kbd className="font-mono text-xs leading-none">g</kbd>
      </button>
    </div>
  );
}

export function ModuleLink({
  module,
  collapsed,
  showTooltips = collapsed,
  open,
  hasChildren,
  onSelect,
}: {
  readonly module: ErpModuleMenu;
  readonly collapsed: boolean;
  readonly showTooltips?: boolean | undefined;
  readonly open: boolean;
  readonly hasChildren: boolean;
  readonly onSelect: (href: string) => void;
}) {
  return (
    <RailLink
      label={module.title}
      icon={module.icon}
      chord={ERP_NAV_CHORDS.find((c) => c.moduleId === module.id)?.key}
      href={resolveModuleScreenHref(module)}
      exact={hasChildren && open}
      context={open}
      hue={hueForCategory(module.category)}
      collapsed={collapsed}
      showTooltips={showTooltips}
      onSelect={onSelect}
    />
  );
}
