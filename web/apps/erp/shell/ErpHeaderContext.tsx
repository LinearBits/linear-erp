import {
  Building2Icon,
  CheckIcon,
  ChevronsUpDownIcon,
  LayoutGridIcon,
  PinIcon,
} from 'lucide-react';
import {
  PopoverMenuPanel,
  popoverMenuItemClass,
  usePopoverMenu,
} from '@linearbits/design/ui/popoverMenu';
import { hueForName, initialsOf } from '@linearbits/sdk';
import { chromeText, cn, focusRing, RADIUS_CTRL } from '@linearbits/sdk/ui';
import { navigateToAppUrl } from '@/lib/navigation/appRoute';
import { filterModulesForProductMode } from '@/lib/navigation/productMode';
import { useAppPathname } from '@/lib/navigation/useAppLocation';
import { useIsMobile } from '@/lib/utils/useMediaQuery';
import { ERP_PATHS, erpModulePath } from '@erp/erpPaths';
import {
  erpPrefsScopeKey,
  updateErpPrefs,
  useErpPrefs,
  withPinToggled,
} from '@erp/hooks/useErpPrefs';
import { useErpBootstrap, useErpCan, useErpCompany, useErpSession } from '@erp/hooks/useErpSession';
import { useErpViewerAccess } from '@erp/hooks/useErpViewerAccess';
import { useErpCurrentWorkspace, useErpWorkspaces } from '@erp/hooks/useErpWorkspaces';
import { ERP_MENU } from './moduleMenu';
import { moduleScreens, resolveModuleScreenHref } from './screens';

const ERP_MODULES = filterModulesForProductMode(ERP_MENU, 'erp');

const PICKER_TRIGGER = cn(
  focusRing,
  RADIUS_CTRL,
  'inline-flex h-[var(--app-header-control)] max-w-44 min-w-0 shrink items-center gap-1.5 px-1.5 text-[length:var(--studio-nav-font)] font-medium text-ink transition-colors hover:bg-panel2 aria-expanded:bg-panel2 motion-reduce:transition-none pointer-coarse:min-h-11',
);

function normalizePath(path: string): string {
  const clean = path.split(/[?#]/)[0] ?? '/';
  if (clean.length > 1 && clean.endsWith('/')) return clean.slice(0, -1);
  return clean || '/';
}

function findActiveErpModule(pathname: string) {
  const cur = normalizePath(pathname);
  return ERP_MODULES.find((mod) => {
    const root = normalizePath(erpModulePath(mod.id));
    return cur === root || cur.startsWith(`${root}/`);
  });
}

function WorkspaceBreadcrumbPicker() {
  const session = useErpSession();
  const directory = useErpWorkspaces({ background: true });
  const workspace = useErpCurrentWorkspace();
  const menu = usePopoverMenu({ align: 'left', width: 268 });
  const isPersonal = session.status !== 'ready';
  const workspaces = directory.data?.workspaces ?? [];
  const label = isPersonal ? 'Select workspace' : (workspace?.tenantName ?? 'Workspace');
  const activeTenantId = isPersonal ? null : session.selection.tenantId;

  if (workspaces.length === 0 && !isPersonal) {
    return (
      <a
        href={ERP_PATHS.workspaces}
        onClick={(e) => {
          if (!e.metaKey && !e.ctrlKey && !e.shiftKey && !e.altKey && e.button === 0) {
            e.preventDefault();
            navigateToAppUrl(ERP_PATHS.workspaces);
          }
        }}
        className={cn(PICKER_TRIGGER, 'no-underline')}
        aria-label={`Workspace: ${label}. Switch workspace`}
      >
        <span
          aria-hidden="true"
          data-erp-hue={hueForName(label)}
          className={cn(chromeText.xs, 'erp-chip size-5 shrink-0 font-bold')}
        >
          {initialsOf(label)}
        </span>
        <span className="min-w-0 truncate">{label}</span>
      </a>
    );
  }

  return (
    <>
      <button
        ref={menu.anchorRef}
        type="button"
        tabIndex={0}
        aria-label={`Workspace: ${label}. Switch workspace`}
        title={label}
        aria-haspopup="menu"
        aria-expanded={menu.open}
        aria-controls={menu.open ? menu.panelId : undefined}
        onClick={menu.toggle}
        className={PICKER_TRIGGER}
      >
        <span
          aria-hidden="true"
          data-erp-hue={isPersonal ? 'cyan' : hueForName(label)}
          className={cn(chromeText.xs, 'erp-chip size-5 shrink-0 font-bold')}
        >
          {isPersonal ? <Building2Icon className="size-3" /> : initialsOf(label)}
        </span>
        <span className="min-w-0 truncate">{label}</span>
        <ChevronsUpDownIcon aria-hidden="true" className="size-3 shrink-0 text-ink3" />
      </button>
      <PopoverMenuPanel menu={menu} role="menu" aria-label="Switch workspace" className="p-1">
        {workspaces.map((item) => {
          const active = item.tenantId === activeTenantId;
          return (
            <button
              key={item.tenantId}
              type="button"
              tabIndex={0}
              role="menuitemradio"
              aria-checked={active}
              className={popoverMenuItemClass(active)}
              onClick={() => {
                menu.close();
                if (!active) {
                  directory.open({
                    tenantId: item.tenantId,
                    companyId: item.defaultCompanyId ?? item.companies[0]?.id,
                  });
                  navigateToAppUrl(ERP_PATHS.workspace);
                }
              }}
            >
              <span
                aria-hidden="true"
                data-erp-hue={hueForName(item.tenantName)}
                className={cn(chromeText.xs, 'erp-chip size-5 shrink-0 font-bold')}
              >
                {initialsOf(item.tenantName)}
              </span>
              <span className="min-w-0 flex-1 truncate">{item.tenantName}</span>
              {active && <CheckIcon aria-hidden="true" className="size-3.5 shrink-0 text-accent" />}
            </button>
          );
        })}
        <div role="separator" className="my-1 border-t border-border-muted" />
        <a
          href={ERP_PATHS.workspaces}
          role="menuitem"
          className={popoverMenuItemClass()}
          onClick={(e) => {
            if (!e.metaKey && !e.ctrlKey && !e.shiftKey && !e.altKey && e.button === 0) {
              e.preventDefault();
              menu.close();
              navigateToAppUrl(ERP_PATHS.workspaces);
            }
          }}
        >
          <LayoutGridIcon aria-hidden="true" className="size-4 shrink-0 text-ink3" />
          <span className="min-w-0 flex-1 truncate">All workspaces</span>
        </a>
      </PopoverMenuPanel>
    </>
  );
}

function CompanyBreadcrumbPicker() {
  const session = useErpSession();
  const directory = useErpWorkspaces({ background: true });
  const bootstrap = useErpBootstrap();
  const activeCompany = useErpCompany();
  const menu = usePopoverMenu({ align: 'left', width: 240 });
  const companies = bootstrap.data?.companies ?? [];

  if (session.status !== 'ready' || companies.length <= 1) return null;

  const companyId = session.selection.companyId || bootstrap.data?.companyId || '';
  const companyName =
    activeCompany?.name ?? companies.find((c) => c.id === companyId)?.name ?? 'Company';

  return (
    <>
      <span className="studio-path-divider" aria-hidden="true" />
      <button
        ref={menu.anchorRef}
        type="button"
        tabIndex={0}
        aria-label={`Company: ${companyName}. Switch company`}
        title={companyName}
        aria-haspopup="menu"
        aria-expanded={menu.open}
        aria-controls={menu.open ? menu.panelId : undefined}
        onClick={menu.toggle}
        className={cn(PICKER_TRIGGER, 'max-w-40 text-ink2 hover:text-ink')}
      >
        <span className="min-w-0 truncate">{companyName}</span>
        <ChevronsUpDownIcon aria-hidden="true" className="size-3 shrink-0 text-ink3" />
      </button>
      <PopoverMenuPanel menu={menu} role="menu" aria-label="Switch company" className="p-1">
        {companies.map((company) => {
          const active = company.id === companyId;
          return (
            <button
              key={company.id}
              type="button"
              tabIndex={0}
              role="menuitemradio"
              aria-checked={active}
              className={popoverMenuItemClass(active)}
              onClick={() => {
                menu.close();
                if (!active) {
                  directory.open({
                    tenantId: session.selection.tenantId,
                    companyId: company.id,
                  });
                }
              }}
            >
              <span className="min-w-0 flex-1 truncate">{company.name}</span>
              {active && <CheckIcon aria-hidden="true" className="size-3.5 shrink-0 text-accent" />}
            </button>
          );
        })}
      </PopoverMenuPanel>
    </>
  );
}

/**
 * Compact company selector shown inside the mobile drawer (`<768px`) when the
 * active workspace has multiple legal entities.
 */
export function ErpMobileCompanyPicker({ onSelected }: { readonly onSelected?: () => void }) {
  const session = useErpSession();
  const directory = useErpWorkspaces({ background: true });
  const bootstrap = useErpBootstrap();
  const companies = bootstrap.data?.companies ?? [];
  if (session.status !== 'ready' || companies.length <= 1) return null;
  const companyId = session.selection.companyId || bootstrap.data?.companyId || '';

  return (
    <label className="flex min-w-0 items-center gap-2 px-3 pb-2">
      <span className={cn(chromeText.xs, 'shrink-0 font-medium text-ink3')}>Company</span>
      <select
        className="erp-select min-h-9 min-w-0 flex-1 rounded-[var(--radius)] border border-border-control bg-field px-2 text-xs text-ink"
        value={companyId}
        onChange={(event) => {
          directory.open({
            tenantId: session.selection.tenantId,
            companyId: event.target.value,
          });
          onSelected?.();
        }}
      >
        {companies.map((company) => (
          <option key={company.id} value={company.id}>
            {company.name}
          </option>
        ))}
      </select>
    </label>
  );
}

/**
 * ERP header context slot: renders calm `Linear ERP / Workspaces` on the
 * directory page and Supabase-style `[Workspace ▾] / [Company ▾] / Module`
 * pickers inside an active workspace.
 */
export function ErpHeaderContext({
  isWorkspacesDirectory,
}: {
  readonly isWorkspacesDirectory: boolean;
}) {
  const pathname = useAppPathname();
  const isPhone = useIsMobile();
  const session = useErpSession();
  const prefs = useErpPrefs();
  const can = useErpCan();
  const enabled = useErpBootstrap().data?.enabledModules;
  const viewerAccess = useErpViewerAccess();

  if (isWorkspacesDirectory) {
    return (
      <nav aria-label="Breadcrumb" className="app-header__crumbs">
        <span className="app-header__crumb">Linear ERP</span>
        <span className="studio-path-divider" aria-hidden="true" />
        <span className="app-header__location" aria-current="page">
          Workspaces
        </span>
      </nav>
    );
  }

  const activeModule = findActiveErpModule(pathname);
  const cleanPath = normalizePath(pathname);
  const atApps = cleanPath === ERP_PATHS.apps;
  const moduleHref = activeModule
    ? resolveModuleScreenHref(activeModule)
    : atApps
      ? ERP_PATHS.apps
      : ERP_PATHS.workspace;
  const activeScreen = activeModule
    ? moduleScreens(activeModule, can, enabled, viewerAccess.canViewPage)
        .filter((screen) => {
          const target = normalizePath(screen.href);
          return cleanPath === target || cleanPath.startsWith(`${target}/`);
        })
        .sort((a, b) => b.href.length - a.href.length)[0]
    : undefined;
  const showScreenCrumb = Boolean(
    activeModule &&
    activeScreen &&
    activeScreen.label !== activeModule.title &&
    normalizePath(activeScreen.href) !== normalizePath(moduleHref),
  );
  const atModuleHome = activeModule
    ? !showScreenCrumb &&
      (cleanPath === normalizePath(moduleHref) ||
        cleanPath === normalizePath(erpModulePath(activeModule.id)))
    : atApps || cleanPath === ERP_PATHS.workspace || cleanPath === ERP_PATHS.home;

  const scopeKey = erpPrefsScopeKey(session.status === 'ready' ? session.selection.tenantId : null);
  const pinTarget = activeModule
    ? {
        path:
          (showScreenCrumb && activeScreen ? activeScreen.href : moduleHref).replace(
            /^\/erp(?=\/|$)/,
            '',
          ) || '/',
        label: showScreenCrumb && activeScreen ? activeScreen.label : activeModule.title,
        moduleId: activeModule.id,
      }
    : null;
  const normalizedTargetPath = pinTarget ? normalizePath(pinTarget.path) : null;
  const isPinned = Boolean(
    normalizedTargetPath &&
    (prefs.pinned[scopeKey] ?? []).some(
      (screen) =>
        normalizePath(screen.path.replace(/^\/erp(?=\/|$)/, '') || '/') === normalizedTargetPath,
    ),
  );

  return (
    <nav aria-label="Workspace breadcrumb" className="app-header__crumbs flex min-w-0 items-center">
      <WorkspaceBreadcrumbPicker />
      {!isPhone && (
        <>
          <CompanyBreadcrumbPicker />
          <span className="studio-path-divider" aria-hidden="true" />
          <a
            href={moduleHref}
            aria-current={atModuleHome ? 'page' : undefined}
            className={cn(
              focusRing,
              RADIUS_CTRL,
              'app-header__crumb inline-flex h-[var(--app-header-control)] min-w-0 max-w-44 items-center px-1.5 text-[length:var(--studio-nav-font)] font-medium no-underline transition-colors hover:bg-panel2 hover:text-ink pointer-coarse:min-h-11',
              atModuleHome ? 'text-ink' : 'text-ink2',
            )}
            onClick={(event) => {
              if (
                !event.metaKey &&
                !event.ctrlKey &&
                !event.shiftKey &&
                !event.altKey &&
                event.button === 0
              ) {
                event.preventDefault();
                navigateToAppUrl(moduleHref);
              }
            }}
          >
            <span className="truncate">{activeModule?.title ?? (atApps ? 'Apps' : 'Home')}</span>
          </a>
          {showScreenCrumb && activeScreen ? (
            <span className="hidden min-w-0 items-center xl:inline-flex">
              <span className="studio-path-divider" aria-hidden="true" />
              <span
                aria-current="page"
                title={activeScreen.label}
                className="app-header__location inline-flex h-[var(--app-header-control)] max-w-44 min-w-0 items-center px-1.5 text-[length:var(--studio-nav-font)] font-medium text-ink"
              >
                <span className="truncate">{activeScreen.label}</span>
              </span>
            </span>
          ) : null}
          {pinTarget ? (
            <button
              type="button"
              tabIndex={0}
              aria-pressed={isPinned}
              aria-label={
                isPinned
                  ? `Unpin ${pinTarget.label} from sidebar`
                  : `Pin ${pinTarget.label} to sidebar`
              }
              title={isPinned ? 'Unpin from sidebar' : 'Pin to sidebar'}
              onClick={() => updateErpPrefs((p) => withPinToggled(p, scopeKey, pinTarget))}
              className={cn(
                focusRing,
                RADIUS_CTRL,
                'ms-0.5 inline-flex size-7 shrink-0 items-center justify-center transition-colors hover:bg-panel2 hover:text-ink pointer-coarse:size-11',
                isPinned ? 'text-accent' : 'text-ink3',
              )}
            >
              <PinIcon aria-hidden="true" className={cn('size-3.5', isPinned && 'fill-current')} />
            </button>
          ) : null}
        </>
      )}
    </nav>
  );
}
