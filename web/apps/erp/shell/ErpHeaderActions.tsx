import { useMemo } from 'react';
import { ChevronDownIcon, KeyboardIcon, PlusIcon, ShieldCheckIcon } from 'lucide-react';
import {
  PopoverMenuPanel,
  popoverMenuItemClass,
  usePopoverMenu,
} from '@linearbits/design/ui/popoverMenu';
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

/** The ERP's own buttons in the platform header: create a record, and the shortcuts sheet. */
export function ErpHeaderActions({ onOpenShortcuts }: { readonly onOpenShortcuts: () => void }) {
  const creates = useCreateActions();
  const waiting = useWaitingApprovals({ poll: true });
  const total = waiting.reduce((sum, entry) => sum + entry.count, 0);
  const menu = usePopoverMenu({ align: 'right', width: 256 });
  return (
    <div className="flex items-center gap-0.5">
      {waiting[0] && (
        <button
          tabIndex={0}
          type="button"
          title={`Waiting for you: ${waiting.map((entry) => entry.label).join(', ')}`}
          onClick={() => navigateToAppUrl(waiting[0]!.href)}
          className={cn(BUTTON, 'text-ink')}
        >
          <ShieldCheckIcon aria-hidden="true" className="size-3.5 text-accent" />
          {formatCount(total)} waiting
        </button>
      )}
      {creates.length > 0 && (
        <button
          tabIndex={0}
          ref={menu.anchorRef}
          type="button"
          aria-haspopup="menu"
          aria-expanded={menu.open}
          aria-controls={menu.open ? menu.panelId : undefined}
          title="Create a record"
          onClick={menu.toggle}
          className={BUTTON}
        >
          <PlusIcon aria-hidden="true" className="size-3.5" />
          New
          <ChevronDownIcon aria-hidden="true" className="size-3" />
        </button>
      )}
      <button
        tabIndex={0}
        type="button"
        aria-label="Keyboard shortcuts"
        aria-keyshortcuts="?"
        title="Keyboard shortcuts (?)"
        onClick={onOpenShortcuts}
        className={BUTTON}
      >
        <KeyboardIcon aria-hidden="true" className="size-3.5" />
      </button>
      <PopoverMenuPanel menu={menu} role="menu" aria-label="Create a record" className="p-1">
        {creates.map((create) => (
          <button
            tabIndex={0}
            key={create.href}
            type="button"
            role="menuitem"
            onClick={() => {
              menu.close();
              navigateToAppUrl(create.href);
            }}
            className={popoverMenuItemClass()}
          >
            <span className="min-w-0 flex-1 truncate">New {nounInSentence(create.noun)}</span>
            <span className={cn(chromeText.xs, 'max-w-28 shrink-0 truncate text-ink3')}>
              {create.module.title}
            </span>
          </button>
        ))}
      </PopoverMenuPanel>
    </div>
  );
}
