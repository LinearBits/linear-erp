import { useEffect, useMemo, useState, type ReactNode } from 'react';
import { MegaphoneIcon, Minimize2Icon, XIcon } from 'lucide-react';
import { PlatformHostProvider } from '@linearbits/sdk';
import { BannerStack, BannerStackProvider, chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { useAppPathname } from '@/lib/navigation/useAppLocation';
import { useMediaQuery } from '@/lib/utils/useMediaQuery';
import { ERP_PATHS } from '@erp/erpPaths';
import { AppHeaderActions, AppHeaderContextPortal } from '@/shell/AppHeaderContext';
import { openGlobalSearch } from '@/shell/search/searchEvents';
import { useRegisteredModules } from '@erp/components/ErpRegistry';
import { isBehindModal, isPopupOpen } from '@erp/components/pageKeys';
import { RoleAccessSheet } from '@erp/components/RoleAccessSheet';
import {
  publishErpWsStatus,
  subscribeErpRoleAccess,
  subscribeErpShortcuts,
} from '@erp/hooks/erpEvents';
import { nextDensity, updateErpPrefs, useErpPrefs, type ErpPrefs } from '@erp/hooks/useErpPrefs';
import { useErpSession } from '@erp/hooks/useErpSession';
import { usePlatformHostValue } from '@erp/hooks/useErpHost';
import { ErpUndoProvider } from '@erp/hooks/useErpUndo';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { fetchActiveAnnouncements } from '@erp-platform/api/platformApi';
import { connectErpWebSocket, type ErpWsEvent } from '@erp/platform/wsClient';
import { ErpChromeContext } from './erpChrome';
import { ErpBackupNotice } from './ErpBackupNotice';
import { ErpChordHud } from './ErpChordHud';
import { ErpHeaderActions } from './ErpHeaderActions';
import { ErpHeaderContext } from './ErpHeaderContext';
import { ErpResilienceBanners } from './ErpResilienceBanners';
import { ErpShortcutsSheet } from './ErpShortcutsSheet';
import { ErpSignInAgainNotice } from './ErpSignInAgainNotice';
import { useErpNavChords } from './useErpNavChords';

/** Inputs that take characters; ticking a checkbox or moving a slider still allows shortcuts. */
const NON_TEXT_INPUTS = new Set([
  'checkbox',
  'radio',
  'range',
  'button',
  'submit',
  'reset',
  'color',
  'file',
]);

function isTypingTarget(target: EventTarget | null): boolean {
  if (!(target instanceof HTMLElement)) return false;
  if (target instanceof HTMLInputElement) return !NON_TEXT_INPUTS.has(target.type);
  return (
    target.isContentEditable ||
    ['TEXTAREA', 'SELECT'].includes(target.tagName) ||
    target.closest('[role="dialog"],[role="alertdialog"]') !== null
  );
}

/**
 * Shift + key view toggles, keyed by physical key (`event.code`) so they work
 * on any keyboard layout; each flips one ERP view preference.
 */
const VIEW_SHORTCUTS: Readonly<Record<string, (prefs: ErpPrefs) => ErpPrefs>> = {
  KeyD: (p) => ({ ...p, density: nextDensity(p.density) }),
  KeyW: (p) => ({ ...p, contentWidth: p.contentWidth === 'full' ? 'contained' : 'full' }),
  KeyF: (p) => ({ ...p, focusMode: !p.focusMode }),
  KeyK: (p) => ({ ...p, showKpis: !p.showKpis }),
};

/** Applies cache invalidations for an inbound ERP WebSocket event. */
export function handleErpWsEvent(
  event: ErpWsEvent,
  refresh: (prefix: string) => void = invalidateErpResources,
): void {
  if (event.type === 'permission_changed') {
    invalidateErpResources('bootstrap:');
    invalidateErpResources('auth:');
    invalidateErpResources('access:');
    invalidateErpResources('entity:Role:');
    invalidateErpResources('entity:UserRole:');
    return;
  }
  const entity =
    event.entity ??
    (typeof event.data?.entity_name === 'string' && event.data.entity_name.trim()
      ? event.data.entity_name.trim()
      : undefined);
  if (entity === 'PlatformAnnouncement') {
    refresh('erp:announcements');
  } else if (entity) {
    refresh(`entity:${entity}:`);
  } else if (event.type.startsWith('notification')) {
    refresh('entity:Notification:');
  }
}

function workspaceRefreshes() {
  const pending = new Set<string>();
  let timer: number | undefined;
  const clear = () => {
    window.clearTimeout(timer);
    timer = undefined;
    pending.clear();
  };
  const queue = (prefix: string) => {
    pending.add(prefix);
    // A fixed window lets a continuous stream refresh without restarting every in-flight read.
    if (timer !== undefined) return;
    timer = window.setTimeout(() => {
      const prefixes = [...pending];
      clear();
      invalidateErpResources(...prefixes);
    }, 200);
  };
  return { onEvent: (event: ErpWsEvent) => handleErpWsEvent(event, queue), clear };
}

/**
 * ERP workspace frame inside the unified AppFrame shell: provides the unified
 * `PlatformHost`, workspace announcement banners, WebSocket entity cache
 * invalidation, and keyboard shortcuts (`?`, `[`, and the Shift view toggles). Navigation chrome lives in
 * the single persistent shell-owned PlatformSidebar and `⌘K` palette. `?` opens
 * the ERP's sheet only when no page listener took the key (`preventDefault`,
 * as `usePageKeys({ '?': … })` does) or opened a dialog for it.
 */
export function ErpLayout({ children }: { readonly children: ReactNode }) {
  const session = useErpSession();
  const pathname = useAppPathname();
  const isWorkspacesDirectory =
    pathname === ERP_PATHS.workspaces || pathname.startsWith(`${ERP_PATHS.workspaces}/`);
  const host = usePlatformHostValue('erp');
  const prefs = useErpPrefs();
  const compactHeader = useMediaQuery('(max-width: 1023px)');
  const registeredModules = useRegisteredModules();
  const [shortcutsOpen, setShortcutsOpen] = useState(false);
  const [roleAccessOpen, setRoleAccessOpen] = useState(false);
  const [wsDisconnected, setWsDisconnected] = useState(false);

  const chrome = useMemo(
    () => ({
      openPalette: () => openGlobalSearch(),
      openShortcuts: () => setShortcutsOpen(true),
      openRoleAccess: () => setRoleAccessOpen(true),
    }),
    [],
  );

  const visibleModuleIds = useMemo(
    () => (registeredModules.length > 0 ? new Set(registeredModules.map((m) => m.id)) : null),
    [registeredModules],
  );
  const navChords = useErpNavChords(visibleModuleIds);

  useEffect(() => subscribeErpRoleAccess(() => setRoleAccessOpen(true)), []);
  useEffect(() => subscribeErpShortcuts(() => setShortcutsOpen(true)), []);
  useEffect(() => {
    publishErpWsStatus(!wsDisconnected);
    return () => publishErpWsStatus(true);
  }, [wsDisconnected]);

  const activeTenantId = session.status === 'ready' ? session.selection.tenantId : null;
  const activeCompanyId = session.status === 'ready' ? session.selection.companyId : undefined;
  const announcements = useErpResource(
    activeTenantId ? 'erp:announcements' : null,
    fetchActiveAnnouncements,
  );
  const [dismissedAnnouncementIds, setDismissedAnnouncementIds] = useState<readonly string[]>([]);
  const visibleAnnouncements = useMemo(
    () =>
      (announcements.data ?? []).filter(
        (item) => !dismissedAnnouncementIds.includes(item.id) && (item.title || item.message),
      ),
    [announcements.data, dismissedAnnouncementIds],
  );

  useEffect(() => {
    if (!activeTenantId) {
      setWsDisconnected(false);
      return undefined;
    }
    let hadConnection = false;
    const refreshes = workspaceRefreshes();
    const sub = connectErpWebSocket(refreshes.onEvent, (connected) => {
      if (connected) {
        // Events sent while the socket was down are gone: read everything again.
        if (hadConnection) {
          refreshes.clear();
          invalidateErpResources('');
        }
        hadConnection = true;
        setWsDisconnected(false);
      } else if (hadConnection) {
        setWsDisconnected(true);
      }
    });
    return () => {
      refreshes.clear();
      setWsDisconnected(false);
      sub?.close();
    };
  }, [activeTenantId, activeCompanyId]);

  useEffect(() => {
    let help = 0;
    const onKey = (event: KeyboardEvent) => {
      // A modal (sheet, native <dialog>) or an open menu owns the keys: the
      // shell's shortcuts must not change the page behind it.
      if (event.defaultPrevented || event.repeat || isBehindModal() || isPopupOpen()) return;
      if (event.metaKey || event.ctrlKey || event.altKey || isTypingTarget(event.target)) return;
      if (event.key === '?') {
        // Decided once every listener has had the key, so a page's own `?` sheet wins.
        window.clearTimeout(help);
        help = window.setTimeout(() => {
          if (!event.defaultPrevented && !isBehindModal()) setShortcutsOpen(true);
        });
      } else if (event.shiftKey) {
        const toggle = VIEW_SHORTCUTS[event.code];
        if (!toggle || document.documentElement.dataset['posRegister']) return;
        event.preventDefault();
        updateErpPrefs(toggle);
      }
    };
    window.addEventListener('keydown', onKey);
    return () => {
      window.removeEventListener('keydown', onKey);
      window.clearTimeout(help);
    };
  }, []);

  useEffect(() => {
    const root = document.documentElement;
    root.dataset['erpDensity'] = prefs.density;
    return () => {
      delete root.dataset['erpDensity'];
    };
  }, [prefs.density]);

  useEffect(() => {
    const root = document.documentElement;
    if (prefs.focusMode) root.dataset['erpFocus'] = 'true';
    else delete root.dataset['erpFocus'];
    return () => {
      delete root.dataset['erpFocus'];
    };
  }, [prefs.focusMode]);

  return (
    <div
      className="erp-app relative flex min-h-0 min-w-0 flex-1 flex-col bg-studio text-ink"
      data-erp-hue="indigo"
      data-density={prefs.density}
      data-width={prefs.contentWidth}
    >
      <AppHeaderContextPortal>
        <ErpHeaderContext isWorkspacesDirectory={isWorkspacesDirectory} />
      </AppHeaderContextPortal>
      {!isWorkspacesDirectory && (
        <AppHeaderActions>
          <ErpHeaderActions key={compactHeader ? 'compact' : 'wide'} compact={compactHeader} />
        </AppHeaderActions>
      )}
      <ErpResilienceBanners wsDisconnected={wsDisconnected} />
      <ErpSignInAgainNotice tenantId={activeTenantId} />
      <ErpBackupNotice />
      {visibleAnnouncements.length > 0 && (
        <div className="flex shrink-0 flex-col gap-1 border-b border-border-default bg-surface-75 px-3 py-2 sm:px-4">
          {visibleAnnouncements.map((item) => (
            <div
              key={item.id}
              role={item.severity === 'critical' ? 'alert' : 'status'}
              className={cn(
                chromeText.xs,
                'flex flex-wrap items-center justify-between gap-2 rounded-[var(--radius)] border px-3 py-1.5',
                item.severity === 'critical'
                  ? 'border-bad/40 bg-badbg text-bad'
                  : item.severity === 'warning'
                    ? 'border-warn/40 bg-warnbg text-warn'
                    : 'border-border-default bg-surface-100 text-ink',
              )}
            >
              <div className="flex min-w-0 flex-1 items-start gap-2">
                <MegaphoneIcon aria-hidden="true" className="mt-0.5 size-3.5 shrink-0" />
                <div className="flex min-w-0 flex-wrap items-baseline gap-x-2 gap-y-0.5 break-words">
                  <span className="min-w-0 font-semibold">{item.title}</span>
                  {item.message && <span className="min-w-0 text-ink2">{item.message}</span>}
                  {item.action_url && (
                    <a
                      href={item.action_url}
                      target="_blank"
                      rel="noopener noreferrer"
                      className={cn(focusRing, 'font-medium underline underline-offset-2')}
                    >
                      Learn more
                    </a>
                  )}
                </div>
              </div>
              <button
                tabIndex={0}
                type="button"
                aria-label={`Dismiss announcement ${item.title}`}
                onClick={() => setDismissedAnnouncementIds((prev) => [...prev, item.id])}
                className={cn(
                  focusRing,
                  'grid size-7 shrink-0 place-items-center rounded text-ink3 hover:bg-surface-200 hover:text-ink',
                )}
              >
                <XIcon aria-hidden="true" className="size-3.5" />
              </button>
            </div>
          ))}
        </div>
      )}
      <ErpChromeContext.Provider value={chrome}>
        <PlatformHostProvider value={host}>
          <BannerStackProvider>
            <ErpUndoProvider>{children}</ErpUndoProvider>
            <BannerStack />
          </BannerStackProvider>
        </PlatformHostProvider>
      </ErpChromeContext.Provider>
      <ErpShortcutsSheet open={shortcutsOpen} onClose={() => setShortcutsOpen(false)} />
      <RoleAccessSheet open={roleAccessOpen} onClose={() => setRoleAccessOpen(false)} />
      <ErpChordHud pending={navChords.pending} chords={navChords.chords} />
      {prefs.focusMode && (
        <button
          tabIndex={0}
          type="button"
          onClick={() => updateErpPrefs((p) => ({ ...p, focusMode: false }))}
          aria-keyshortcuts="Shift+F"
          className={cn(
            focusRing,
            chromeText.xs,
            'erp-focus-exit fixed bottom-[max(1rem,env(safe-area-inset-bottom))] start-4 z-[var(--z-chrome)] inline-flex items-center gap-1.5 rounded-full border border-border-overlay bg-overlay px-3 py-2 font-medium text-ink shadow-theme-lg transition-colors hover:border-border-control-hover',
          )}
        >
          <Minimize2Icon aria-hidden="true" className="size-3.5" />
          Leave focus mode
        </button>
      )}
    </div>
  );
}
