import { useSyncExternalStore, type ReactNode } from 'react';
import { Building2, ChevronsUpDown, Pin, ServerCog, ShieldCheck, X } from 'lucide-react';
import {
  chromeText,
  cn,
  focusRing,
  INPUT_CLS,
  RADIUS_CTRL,
  SidebarTooltip,
} from '@linearbits/sdk/ui';
import { getAdminUrl } from '@/lib/adminUrl';
import { subscribeAppLocation } from '@/lib/navigation/useAppLocation';
import { ERP_PATHS, erpModulePath } from '@erp/erpPaths';
import { hueForCategory, hueForName, initialsOf, type PlatformModule } from '@linearbits/sdk';
import { humanize } from '@erp/kit/entity';
import { CHORD_HINT_DELAY_MS, chordHint, ERP_NAV_CHORDS } from '@erp/kit/navChords';
import {
  erpPrefsScopeKey,
  updateErpPrefs,
  useErpPrefs,
  withPinToggled,
} from '@erp/hooks/useErpPrefs';
import { useErpBootstrap, useErpCompany, useErpRole, useErpSession } from '@erp/hooks/useErpSession';
import { useErpCurrentWorkspace, useErpWorkspaces } from '@erp/hooks/useErpWorkspaces';
import { isModuleInProductMode } from '@/lib/navigation/productMode';
import { ERP_MODULES } from './moduleRegistry';
import {
  moduleAppRoot,
  moduleScreens,
  resolveModuleScreenHref,
  savedScreenContext,
} from './screens';

const linkBase = cn(
  chromeText.sm,
  focusRing,
  RADIUS_CTRL,
  'erp-rail__link flex min-w-0 items-center gap-2 px-2 text-ink2 transition-colors hover:bg-surface-200 hover:text-ink',
);

const activeClass = 'active font-medium text-ink';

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
  module: PlatformModule,
  currentPath: string,
  can: (p: string | undefined) => boolean,
  enabled: ReadonlySet<string> | undefined,
  canViewPage: (m: PlatformModule, p: NonNullable<PlatformModule['pages']>[number]) => boolean,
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
      className={cn(linkBase, active && activeClass, className)}
    >
      {children}
    </a>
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
  const role = useErpRole() ?? workspace?.role;

  const isPersonal = session.status !== 'ready';
  const tenantName = workspace?.tenantName ?? 'Workspace';
  const name = isPersonal ? 'Select workspace' : (activeCompany?.name ?? tenantName);
  const subtitle = isPersonal
    ? directory.data?.workspaces.length
      ? `${directory.data.workspaces.length} company ${directory.data.workspaces.length === 1 ? 'workspace' : 'workspaces'}`
      : 'Personal workspace'
    : [humanize(role ?? ''), activeCompany?.name ? tenantName : ''].filter(Boolean).join(' · ');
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
            'erp-rail__workspace flex w-full min-w-0 items-center gap-2 transition-colors hover:bg-surface-200',
            collapsed ? 'justify-center px-0' : 'px-1.5',
          )}
          aria-label={`Workspace: ${name}. Switch workspace`}
        >
          <span
            aria-hidden="true"
            data-erp-hue={isPersonal ? 'cyan' : hueForName(name)}
            className={cn(chromeText.tight, 'erp-chip size-7 shrink-0 font-bold')}
          >
            {isPersonal ? <Building2 className="size-3.5" /> : initialsOf(name)}
          </span>
          {!collapsed && (
            <>
              <span className="min-w-0 flex-1">
                <span className={cn(chromeText.sm, 'block truncate font-semibold text-ink')}>
                  {name}
                </span>
                <span className={cn(chromeText.xs, 'block truncate text-ink3')}>
                  {subtitle}
                </span>
              </span>
              <ChevronsUpDown aria-hidden="true" className="size-3.5 shrink-0 text-ink3" />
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
      <SidebarTooltip label="Platform Admin" enabled={showTooltips}>
        <UnifiedLink
          href={platformHref}
          hue="indigo"
          onSelect={onSelect}
          className={cn('mt-0.5', collapsed && 'w-8 justify-center px-0')}
        >
          <span aria-hidden="true" className="erp-chip size-5">
            <ServerCog className="size-4" strokeWidth={1.65} />
          </span>
          {collapsed ? <span className="sr-only">Platform Admin</span> : 'Platform Admin'}
        </UnifiedLink>
      </SidebarTooltip>
    );
  }
  return (
    <>
      <SidebarTooltip label="Admin console" enabled={showTooltips}>
        <UnifiedLink
          href={getAdminUrl()}
          hue="indigo"
          onSelect={onSelect}
          className={cn('mt-0.5', collapsed && 'w-8 justify-center px-0')}
        >
          <span aria-hidden="true" className="erp-chip size-5">
            <ShieldCheck className="size-4" strokeWidth={1.65} />
          </span>
          {collapsed ? <span className="sr-only">Admin console</span> : 'Admin console'}
        </UnifiedLink>
      </SidebarTooltip>
      {showPlatform && !collapsed && (
        <ul className="erp-rail__sub mt-0.5 mb-1 ms-[1.1rem] flex flex-col gap-0.5 border-s ps-2">
          <li>
            <UnifiedLink
              href={platformHref}
              exact
              hue="indigo"
              onSelect={onSelect}
              className="py-0.5 text-[0.8rem]"
            >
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
  const prefs = useErpPrefs();
  const scopeKey = erpPrefsScopeKey(session.status === 'ready' ? session.selection.tenantId : null);
  const pinned = (prefs.pinned[scopeKey] ?? []).filter((screen) =>
    ERP_MODULES.some((m) => m.id === screen.moduleId && isModuleInProductMode(m, 'erp')),
  );
  if (pinned.length === 0) return null;
  return (
    <div className="mb-1">
      {!collapsed && (
        <p className="heading-meta flex items-center gap-1.5 px-1.5 pt-2 pb-1 text-foreground-lighter">
          <Pin aria-hidden="true" className="size-3" />
          Pinned
        </p>
      )}
      <ul className="flex flex-col gap-0.5" aria-label="Pinned screens">
        {pinned.map((screen) => {
          const module = ERP_MODULES.find((m) => m.id === screen.moduleId);
          if (!module) return null;
          const Icon = module.icon;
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
                  className={collapsed ? 'w-8 justify-center px-0' : 'pe-7'}
                >
                  <span aria-hidden="true" className="erp-chip size-5">
                    <Icon className="size-4" strokeWidth={1.65} />
                  </span>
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
                  type="button"
                  aria-label={`Unpin ${label}`}
                  onClick={() => updateErpPrefs((p) => withPinToggled(p, scopeKey, screen))}
                  className={cn(
                    focusRing,
                    'erp-rail__unpin grid place-items-center rounded text-ink3 opacity-0 group-hover/pin:opacity-100 hover:text-ink focus-visible:opacity-100',
                  )}
                >
                  <X aria-hidden="true" className="size-3" />
                </button>
              )}
            </li>
          );
        })}
      </ul>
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
  readonly module: PlatformModule;
  readonly collapsed: boolean;
  readonly showTooltips?: boolean | undefined;
  readonly open: boolean;
  readonly hasChildren: boolean;
  readonly onSelect: (href: string) => void;
}) {
  const Icon = module.icon;
  const href = resolveModuleScreenHref(module);
  const chord = chordHint(ERP_NAV_CHORDS.find((c) => c.moduleId === module.id)?.key);
  return (
    <SidebarTooltip
      label={module.title}
      shortcut={chord}
      enabled={showTooltips}
      expandedDelayMs={chord && CHORD_HINT_DELAY_MS}
    >
      <UnifiedLink
        href={href}
        exact={hasChildren && open}
        context={open}
        hue={hueForCategory(module.category)}
        onSelect={onSelect}
        className={collapsed ? 'w-8 justify-center px-0' : undefined}
      >
        <span aria-hidden="true" className="erp-chip size-5">
          <Icon className="size-4" strokeWidth={1.65} />
        </span>
        {collapsed ? (
          <span className="sr-only">{module.title}</span>
        ) : (
          <span className="truncate">{module.title}</span>
        )}
      </UnifiedLink>
    </SidebarTooltip>
  );
}
