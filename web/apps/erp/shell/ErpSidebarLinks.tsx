import { useSyncExternalStore, type ComponentProps, type ReactNode } from 'react';
import {
  Building2Icon,
  ChevronsUpDownIcon,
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
  INPUT_CLS,
  RADIUS_CTRL,
  SidebarGroup,
  SidebarRowIcon,
  SidebarRowLabel,
  sidebarRowClass,
  SidebarTooltip,
} from '@linearbits/sdk/ui';
import { getAdminUrl } from '@/lib/adminUrl';
import { subscribeAppLocation } from '@/lib/navigation/useAppLocation';
import { ERP_PATHS, erpModulePath } from '@erp/erpPaths';
import { hueForCategory, hueForName, initialsOf } from '@linearbits/sdk';
import { CHORD_HINT_DELAY_MS, chordHint, ERP_NAV_CHORDS } from '@erp/kit/navChords';
import {
  erpPrefsScopeKey,
  updateErpPrefs,
  useErpPrefs,
  withPinToggled,
} from '@erp/hooks/useErpPrefs';
import {
  useErpBootstrap,
  useErpCan,
  useErpCompany,
  useErpSession,
} from '@erp/hooks/useErpSession';
import { useErpViewerAccess } from '@erp/hooks/useErpViewerAccess';
import { useErpCurrentWorkspace, useErpWorkspaces } from '@erp/hooks/useErpWorkspaces';
import type { ErpModuleMenu } from '@erp/kit/moduleMenu';
import { sessionRoleNames } from '@erp/kit/roleAccess';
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

export function WorkspaceSwitcher({
  collapsed,
  showTooltips = collapsed,
  onSelect,
}: {
  readonly collapsed: boolean;
  readonly showTooltips?: boolean | undefined;
  readonly onSelect: (href: string) => void;
}) {
  const session = useErpSession();
  const directory = useErpWorkspaces({ background: true });
  const bootstrap = useErpBootstrap();
  const workspace = useErpCurrentWorkspace();
  const activeCompany = useErpCompany();
  const roles = sessionRoleNames(bootstrap.data?.roles, bootstrap.data?.role ?? workspace?.role);
  const role = roles.length > 1 ? `${roles[0]} +${roles.length - 1}` : roles[0];

  const isPersonal = session.status !== 'ready';
  const tenantName = workspace?.tenantName ?? 'Workspace';
  const name = isPersonal ? 'Select workspace' : (activeCompany?.name ?? tenantName);
  const subtitle = isPersonal
    ? directory.data?.workspaces.length
      ? `${directory.data.workspaces.length} company ${directory.data.workspaces.length === 1 ? 'workspace' : 'workspaces'}`
      : 'Personal workspace'
    : [role ?? '', activeCompany?.name ? tenantName : ''].filter(Boolean).join(' · ');
  const companies = bootstrap.data?.companies ?? [];
  const companyId = (!isPersonal && session.selection.companyId) || bootstrap.data?.companyId || '';

  return (
    <div className="erp-rail__identity flex shrink-0 flex-col gap-1.5 border-b border-border-default">
      <SidebarTooltip label={`${name} — Switch workspace`} enabled={showTooltips}>
        <a
          href={ERP_PATHS.workspaces}
          onClick={(e) => {
            if (!e.metaKey && !e.ctrlKey && !e.shiftKey && !e.altKey && e.button === 0) {
              e.preventDefault();
              onSelect(ERP_PATHS.workspaces);
            }
          }}
          className={cn(
            focusRing,
            RADIUS_CTRL,
            'erp-rail__workspace flex w-full min-w-0 items-center gap-2 text-start transition-colors hover:bg-surface-200',
            collapsed
              ? 'justify-center px-0'
              : 'rounded-lg border border-border-muted bg-surface-100 px-2 py-1.5',
          )}
          aria-label={`Workspace: ${name}. Switch workspace`}
        >
          <span
            aria-hidden="true"
            data-erp-hue={isPersonal ? 'cyan' : hueForName(name)}
            className={cn(chromeText.tight, 'erp-chip size-7 shrink-0 font-bold')}
          >
            {isPersonal ? <Building2Icon className="size-3.5" /> : initialsOf(name)}
          </span>
          {!collapsed && (
            <>
              <span className="min-w-0 flex-1">
                <span className={cn(chromeText.sm, 'block truncate font-semibold text-ink')}>
                  {name}
                </span>
                {subtitle && (
                  <span className={cn(chromeText.xs, 'block truncate text-ink3')}>{subtitle}</span>
                )}
              </span>
              <ChevronsUpDownIcon aria-hidden="true" className="size-3.5 shrink-0 text-ink3" />
            </>
          )}
        </a>
      </SidebarTooltip>
      {!collapsed && !isPersonal && companies.length > 1 && (
        <label className="px-1">
          <span className="sr-only">Company</span>
          <select
            className={cn(
              INPUT_CLS,
              'erp-select erp-rail__company border-border-control bg-field hover:border-border-control-hover',
            )}
            value={companyId}
            onChange={(e) =>
              directory.open({ tenantId: session.selection.tenantId, companyId: e.target.value })
            }
          >
            {companies.map((company) => (
              <option key={company.id} value={company.id}>
                {company.name}
              </option>
            ))}
          </select>
        </label>
      )}
    </div>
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
