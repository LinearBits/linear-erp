import {
  Suspense,
  useCallback,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  useSyncExternalStore,
  type ReactNode,
} from 'react';
import { Navigate, useNavigate } from 'react-router-dom';
import type { LucideIcon } from 'lucide-react';
import { useAppRuntime } from '@/lib/runtime/RuntimeContext';
import { ErpPage } from '@erp/components/ErpPage';
import { useErpPrefsSlice } from '@erp/hooks/useErpPrefs';
import { HeaderSlotContext } from '../components/app/AppHeader';
import {
  PAGE_NAMES,
  bootRedirect,
  navigateTo,
  notePage,
  routeHref,
  setNavigator,
  type AppPage,
} from '../components/app/appNavigation';
import { installGlobalErrorHandlers } from '../components/app/globalErrors';
import { LocalOnlyNotice } from '../components/app/LocalOnlyNotice';
import { ProjectConflictMergeSheet } from '../components/app/ProjectConflictMergeSheet';
import { TabConflictBanner } from '../components/app/TabConflictBanner';
import { TooltipHost } from '../components/app/useTooltip';
import { CatalogImportProvider } from '../erp/CatalogImportProvider';
import { useProjectStore } from '../store/projectStore';
import { RouteErrorBoundary, RouteFallback } from './RouteError';
import {
  applyMergedConflict,
  bootStudio,
  conflictState,
  loadConflictPair,
  resolveConflict,
  studioAutosave,
  subscribeConflictState,
} from './studioSession';

/**
 * Hosts one PriceTag Studio screen inside the ERP page frame: the studio's
 * scoped styles and tokens, the open project (loaded once), the tab-conflict
 * banner or the notice that the project is saved on this device only, header
 * actions rendered into the ERP header, tooltips, and the Catalog import.
 * `scroll` makes the studio root the page's scroller (the canvas pages manage
 * their own). The ERP view options reach the studio too:
 * density sets its page rhythm (frame.css), and the page width and page
 * descriptions options apply through `StudioRoot`.
 */
export function StudioFrame({
  page,
  icon,
  title,
  description,
  scroll = false,
  children,
}: {
  page: AppPage;
  icon: LucideIcon;
  title?: string | undefined;
  description?: string | undefined;
  scroll?: boolean | undefined;
  children: (banner: ReactNode) => ReactNode;
}) {
  const runtime = useAppRuntime();
  const navigate = useNavigate();
  const [redirect] = useState<AppPage | null>(() => {
    notePage(page, runtime);
    const fresh = bootStudio(runtime);
    return fresh
      ? bootRedirect(page, window.location.search, useProjectStore.getState().nodes.length)
      : null;
  });
  const [slot, setSlot] = useState<HTMLElement | null>(null);
  const routeRef = useRef<HTMLDivElement>(null);
  const subscribeConflict = useCallback(
    (listener: () => void) => subscribeConflictState(listener, runtime),
    [runtime],
  );
  const getConflictSnapshot = useCallback(() => conflictState(runtime), [runtime]);
  const { conflict, keepFailed } = useSyncExternalStore(
    subscribeConflict,
    getConflictSnapshot,
    getConflictSnapshot,
  );

  useLayoutEffect(() => {
    const go = (to: string, options?: { replace?: boolean }) => {
      void navigate(to, options);
    };
    return setNavigator(go, runtime);
  }, [navigate, runtime]);

  useEffect(() => installGlobalErrorHandlers({ session: null }), []);

  useLayoutEffect(() => {
    // Away from the editor a tab with nothing unsaved just follows the other
    // tab before the banner could paint; one with unsaved work shows it.
    const autosave = studioAutosave(runtime);
    if (!conflict || page === 'editor' || !autosave?.isClean()) return;
    autosave.reloadStored();
  }, [conflict, page, runtime]);

  useLayoutEffect(() => {
    const route = routeRef.current;
    if (!route) return;
    const measure = () => route.style.setProperty('--pt-view-h', `${route.clientHeight}px`);
    measure();
    if (typeof ResizeObserver === 'undefined') return;
    const observer = new ResizeObserver(measure);
    observer.observe(route);
    return () => observer.disconnect();
  }, []);

  useEffect(() => () => studioAutosave(runtime)?.flush(), [runtime]);

  if (redirect) return <Navigate to={routeHref(redirect)} replace />;

  const focusPage = () => {
    const active = document.activeElement;
    if (active && active !== document.body && !active.closest('.tab-conflict')) return;
    routeRef.current?.focus({ preventScroll: true });
  };

  const [mergePair, setMergePair] = useState<ReturnType<typeof loadConflictPair>>(null);
  const activeMergePair = conflict?.kind === 'changed' ? mergePair : null;

  const banner = conflict ? (
    <>
      <TabConflictBanner
        kind={conflict.kind}
        keepFailed={keepFailed}
        onMerge={conflict.kind === 'changed' ? () => setMergePair(loadConflictPair()) : undefined}
        onReload={() => {
          setMergePair(null);
          resolveConflict('reload', () => navigateTo('home', undefined, runtime), runtime);
          focusPage();
        }}
        onKeepMine={() => {
          setMergePair(null);
          if (resolveConflict('keep', () => undefined, runtime)) focusPage();
        }}
      />
      {activeMergePair && (
        <ProjectConflictMergeSheet
          local={activeMergePair.local}
          remote={activeMergePair.remote}
          onClose={() => setMergePair(null)}
          onKeepCopy={() => {
            setMergePair(null);
            if (resolveConflict('keep', () => undefined, runtime)) focusPage();
          }}
          onApply={(merged) => {
            if (applyMergedConflict(merged, runtime)) {
              setMergePair(null);
              focusPage();
            }
          }}
        />
      )}
    </>
  ) : (
    <LocalOnlyNotice />
  );

  return (
    <ErpPage
      size="full"
      icon={icon}
      title={title ?? PAGE_NAMES[page]}
      description={description}
      actions={<span ref={setSlot} className="contents" />}
      fill
    >
      <StudioRoot scroll={scroll}>
        <HeaderSlotContext.Provider value={slot}>
          <CatalogImportProvider>
            <Suspense fallback={<RouteFallback page={page} />}>
              <RouteErrorBoundary page={page}>
                <div ref={routeRef} className="pt-route app-route" tabIndex={-1}>
                  {children(banner)}
                </div>
              </RouteErrorBoundary>
            </Suspense>
          </CatalogImportProvider>
        </HeaderSlotContext.Provider>
        <TooltipHost />
      </StudioRoot>
    </ErpPage>
  );
}

/**
 * The studio's scoped root. It alone follows the ERP view options, so a
 * change there restyles the page without re-rendering the studio inside:
 * hidden page descriptions hide the heroes' ledes, and the centred page
 * width centres the scrolling screens (the canvases stay full width).
 */
function StudioRoot({ scroll, children }: { scroll: boolean; children: ReactNode }) {
  const showLedes = useErpPrefsSlice((prefs) => prefs.showLedes);
  const contentWidth = useErpPrefsSlice((prefs) => prefs.contentWidth);
  return (
    <div
      className={`erp-price-tags pt-root${scroll ? ' pt-scroll' : ''}`}
      data-ledes={showLedes ? undefined : 'hidden'}
      data-width={scroll && contentWidth === 'contained' ? 'contained' : undefined}
    >
      {children}
    </div>
  );
}
