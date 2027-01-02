import { useMemo, useState } from 'react';
import {
  CalculatorIcon,
  ChevronDownIcon,
  ChevronRightIcon,
  EllipsisIcon,
  HistoryIcon,
  PlusIcon,
  ShieldCheckIcon,
} from 'lucide-react';
import {
  PopoverMenuPanel,
  popoverMenuItemClass,
  usePopoverMenu,
} from '@linearbits/design/ui/popoverMenu';
import { hueForCategory } from '@linearbits/sdk';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { navigateToAppUrl } from '@/lib/navigation/appRoute';
import { filterModulesForProductMode } from '@/lib/navigation/productMode';
import { useAppPathname } from '@/lib/navigation/useAppLocation';
import { nounInSentence } from '@erp/kit/entity';
import { formatCount } from '@erp/kit/format';
import { useErpBootstrap, useErpCan } from '@erp/hooks/useErpSession';
import { useErpViewerAccess } from '@erp/hooks/useErpViewerAccess';
import { ERP_MENU, isErpModuleEnabled } from './moduleMenu';
import { EVERYDAY_SCREENS, screenCreateHref, searchScreens, type ErpScreenEntry } from './screens';
import { ErpScreenHistory } from './ErpScreenHistory';
import { ErpQuickCalculator } from './ErpQuickCalculator';
import { useWaitingApprovals } from './waitingApprovals';

const MAX_ROWS = 10;
const ERP_MODULES = filterModulesForProductMode(ERP_MENU, 'erp');

const BUTTON = cn(
  focusRing,
  'inline-flex h-[var(--app-header-control)] shrink-0 items-center justify-center gap-1.5 rounded-[var(--studio-control)] px-2 text-[length:var(--studio-nav-font)] font-medium text-ink2 transition-colors hover:bg-panel2 hover:text-ink aria-expanded:bg-panel2 aria-expanded:text-ink motion-reduce:transition-none',
);

/** "New <record>" for records the viewer may create: the open module's, then everyday ones. */
function useCreateActions() {
  const moduleId = useAppPathname().match(/^\/erp\/([^/]+)/)?.[1];
  const can = useErpCan();
  const enabled = useErpBootstrap().data?.enabledModules;
  const { isGuest, canViewModule, canViewPage } = useErpViewerAccess();
  return useMemo(() => {
    if (isGuest) return [];
    const visible = ERP_MODULES.filter((m) => isErpModuleEnabled(m, enabled) && canViewModule(m));
    const rank = (screen: ErpScreenEntry) => {
      if (screen.module.id === moduleId) return -1;
      const everyday = EVERYDAY_SCREENS.indexOf(screen.href);
      return everyday < 0 ? EVERYDAY_SCREENS.length : everyday;
    };
    return searchScreens(visible, can, enabled, '', canViewPage)
      .sort((a, b) => rank(a) - rank(b))
      .flatMap((screen) => {
        const href = screenCreateHref(screen, can, enabled, canViewPage);
        return screen.surface && href
          ? [{ href, noun: screen.surface.noun, module: screen.module }]
          : [];
      })
      .slice(0, MAX_ROWS);
  }, [can, canViewModule, canViewPage, enabled, isGuest, moduleId]);
}

const TOOLS = [
  { id: 'history', label: 'Recent screens', icon: HistoryIcon, role: 'menu' },
  { id: 'calculator', label: 'Quick calculator', icon: CalculatorIcon, role: 'dialog' },
] as const;
type Tool = (typeof TOOLS)[number];

function ToolPanel({
  tool,
  menu,
  onBack,
}: {
  readonly tool: Tool;
  readonly menu: ReturnType<typeof usePopoverMenu>;
  readonly onBack?: (() => void) | undefined;
}) {
  return (
    <PopoverMenuPanel
      menu={menu}
      role={tool.role}
      aria-label={tool.label}
      data-erp-popup=""
      className={tool.id === 'history' ? 'p-1' : undefined}
    >
      {tool.id === 'calculator' ? (
        <ErpQuickCalculator onClose={menu.close} />
      ) : (
        <ErpScreenHistory
          onBack={onBack}
          onClose={menu.close}
          onSelect={(href) => {
            menu.close();
            navigateToAppUrl(href);
          }}
        />
      )}
    </PopoverMenuPanel>
  );
}

function HeaderTool({ tool }: { readonly tool: Tool }) {
  const menu = usePopoverMenu({ align: 'right', width: 300 });
  const Icon = tool.icon;
  return (
    <>
      <button
        type="button"
        tabIndex={0}
        ref={menu.anchorRef}
        aria-label={tool.label}
        title={tool.label}
        aria-haspopup={tool.role}
        aria-expanded={menu.open}
        aria-controls={menu.open ? menu.panelId : undefined}
        onClick={menu.toggle}
        className={cn(BUTTON, 'min-w-[var(--app-header-control)] px-1.5')}
      >
        <Icon aria-hidden="true" className="size-4" />
        {tool.id === 'history' && <span className="hidden min-[1440px]:inline">Recent</span>}
      </button>
      <ToolPanel menu={menu} tool={tool} />
    </>
  );
}

export function ErpHeaderActions({ compact = false }: { readonly compact?: boolean }) {
  const creates = useCreateActions();
  const { isGuest } = useErpViewerAccess();
  const [activeTool, setActiveTool] = useState<Tool | null>(null);
  const waiting = useWaitingApprovals({ poll: true });
  const total = waiting.reduce((sum, entry) => sum + entry.count, 0);
  const menu = usePopoverMenu({ align: 'right', width: compact ? 300 : 272 });
  const menuLabel = compact ? 'Workspace actions' : 'Create a record';
  const openDestination = (href: string) => {
    menu.close();
    navigateToAppUrl(href);
  };

  return (
    <div role="group" aria-label="ERP actions" className="flex items-center gap-1">
      {!compact && !isGuest && (
        <div className="flex items-center gap-0.5 border-e border-border-muted pe-1">
          {TOOLS.map((tool) => (
            <HeaderTool key={tool.id} tool={tool} />
          ))}
        </div>
      )}
      {(compact || creates.length > 0) && (
        <button
          tabIndex={0}
          ref={menu.anchorRef}
          type="button"
          data-header-icon-action={compact ? '' : undefined}
          aria-label={compact ? menuLabel : undefined}
          aria-description={
            compact && total > 0 ? `${formatCount(total)} waiting for you` : undefined
          }
          aria-haspopup="menu"
          aria-expanded={menu.open}
          aria-controls={menu.open ? menu.panelId : undefined}
          title={menuLabel}
          onClick={() => {
            setActiveTool(null);
            menu.toggle();
          }}
          className={cn(
            BUTTON,
            compact
              ? 'app-header__icon-btn relative'
              : 'border border-border-brand bg-primary-solid px-2.5 font-semibold text-primary-solid-foreground hover:bg-primary-solid-hover hover:text-primary-solid-foreground aria-expanded:bg-primary-solid-hover aria-expanded:text-primary-solid-foreground',
          )}
        >
          {compact ? (
            <>
              <EllipsisIcon aria-hidden="true" className="size-4" />
              {total > 0 && (
                <span
                  aria-hidden="true"
                  className="absolute end-1.5 top-1.5 size-1.5 rounded-full bg-accent"
                />
              )}
            </>
          ) : (
            <>
              <PlusIcon aria-hidden="true" className="size-3.5" />
              New
              <ChevronDownIcon aria-hidden="true" className="size-3" />
            </>
          )}
        </button>
      )}
      {!compact && waiting[0] && (
        <button
          tabIndex={0}
          type="button"
          title={`Waiting for you: ${waiting.map((entry) => entry.label).join(', ')}`}
          onClick={() => navigateToAppUrl(waiting[0]!.href)}
          className={cn(BUTTON, 'text-ink')}
        >
          <ShieldCheckIcon aria-hidden="true" className="size-3.5 text-accent" />
          <span dir="ltr">{formatCount(total)} waiting</span>
        </button>
      )}
      {compact && !isGuest && activeTool ? (
        <ToolPanel menu={menu} tool={activeTool} onBack={() => setActiveTool(null)} />
      ) : (
        <PopoverMenuPanel
          menu={menu}
          role="menu"
          aria-label={menuLabel}
          className="p-1"
          data-erp-popup=""
        >
          {compact && !isGuest && (
            <div className="mb-1 border-b border-border-muted pb-1">
              {TOOLS.map((tool) => (
                <button
                  type="button"
                  key={tool.id}
                  tabIndex={0}
                  role="menuitem"
                  aria-haspopup={tool.role}
                  className={popoverMenuItemClass()}
                  onClick={() => setActiveTool(tool)}
                >
                  <tool.icon aria-hidden="true" className="size-4 text-ink2" />
                  <span className="flex-1">{tool.label}</span>
                  <ChevronRightIcon
                    aria-hidden="true"
                    className="size-3.5 text-ink3 rtl:rotate-180"
                  />
                </button>
              ))}
            </div>
          )}
          {compact &&
            waiting.map((entry) => (
              <button
                key={entry.id}
                tabIndex={0}
                type="button"
                role="menuitem"
                className={popoverMenuItemClass()}
                onClick={() => openDestination(entry.href)}
              >
                <ShieldCheckIcon aria-hidden="true" className="size-4 text-accent" />
                {entry.label}
              </button>
            ))}
          {creates.map((create) => {
            const Icon = create.module.icon;
            return (
              <button
                tabIndex={0}
                key={create.href}
                type="button"
                role="menuitem"
                onClick={() => openDestination(create.href)}
                className={popoverMenuItemClass()}
              >
                <span
                  aria-hidden="true"
                  data-erp-hue={hueForCategory(create.module.category)}
                  className="erp-chip size-6 shrink-0"
                >
                  <Icon className="size-3.5" />
                </span>
                <span className="min-w-0 flex-1 truncate">New {nounInSentence(create.noun)}</span>
                <span className={cn(chromeText.xs, 'max-w-24 shrink-0 truncate text-ink3')}>
                  {create.module.title}
                </span>
              </button>
            );
          })}
        </PopoverMenuPanel>
      )}
    </div>
  );
}
