import { Suspense, lazy, type ReactNode } from 'react';
import { ErpRailSkeleton } from './ErpRailSkeleton';

const ErpRootHome = lazy(() => import('./ErpRootHome'));
const PublicErpRootHome = lazy(() => import('./public/PublicRootHome'));
const LazyErpSidebarHost = lazy(() =>
  import('./ErpSidebar').then((m) => ({ default: m.ErpSidebarHost })),
);
const LazyPlatformPaletteSync = lazy(() =>
  import('./PlatformPaletteSync').then((m) => ({ default: m.PlatformPaletteSync })),
);
const LazyAppLauncherMenu = lazy(() =>
  import('./AppLauncherMenu').then((m) => ({ default: m.AppLauncherMenu })),
);
const LazyAppContextIdentity = lazy(() =>
  import('./AppContextNav').then((m) => ({ default: m.AppContextIdentity })),
);
const LazyAppContextSections = lazy(() =>
  import('./AppContextNav').then((m) => ({ default: m.AppContextSections })),
);

/**
 * Lazy-loaded `/` dispatcher kept inside `@erp/shell` so `routes.tsx` stays
 * within the sealed-app boundary while keeping root-home chunks off boot.
 */
export function RootHomeEntry({
  loading,
  signedIn,
  fallback,
}: {
  loading: boolean;
  signedIn: boolean;
  fallback: ReactNode;
}) {
  if (loading) return <>{fallback}</>;
  return (
    <Suspense fallback={fallback}>{signedIn ? <ErpRootHome /> : <PublicErpRootHome />}</Suspense>
  );
}

/**
 * Lazy-loaded unified platform sidebar host kept inside `@erp/shell`.
 * `learnSection` is Learn's own sidebar content, shown under Learning.
 */
export function ErpSidebarEntry({
  mobileOpen = false,
  onCloseMobile,
  learnSection,
  mobileFooter,
  defaultCollapsed = false,
}: {
  mobileOpen?: boolean;
  onCloseMobile?: () => void;
  learnSection?: ReactNode;
  mobileFooter?: ReactNode;
  fallbackNavigation?: ReactNode;
  onFallbackSearch?: (() => void) | undefined;
  defaultCollapsed?: boolean | undefined;
}) {
  return (
    <Suspense
      fallback={<ErpRailSkeleton mobileOpen={mobileOpen} defaultCollapsed={defaultCollapsed} />}
    >
      <LazyErpSidebarHost
        mobileOpen={mobileOpen}
        onCloseMobile={onCloseMobile}
        learnSection={learnSection}
        mobileFooter={mobileFooter}
        defaultCollapsed={defaultCollapsed}
      />
    </Suspense>
  );
}

/**
 * Lazy-loaded app switcher for the shell header: a grid button that drops the
 * app launcher. The fallback holds the button's place so the header does not
 * shift. `onOpen` replaces in-place navigation for a host with its own rules.
 */
export function AppLauncherEntry({ onOpen }: { onOpen?: ((href: string) => void) | undefined }) {
  return (
    <Suspense fallback={<span aria-hidden="true" className="app-header__icon-btn shrink-0" />}>
      <LazyAppLauncherMenu onOpen={onOpen} />
    </Suspense>
  );
}

/**
 * The app the viewer is in, for the shell header: its name and a menu of its
 * sections. The fallback is the plain page label, so the header never shifts.
 */
export function AppContextIdentityEntry({
  fallbackLabel,
  pageTitle,
  sectionsInline,
}: {
  fallbackLabel?: string | null | undefined;
  pageTitle?: string | null | undefined;
  sectionsInline?: boolean | undefined;
}) {
  return (
    <Suspense
      fallback={
        fallbackLabel ? <span className="app-header__location">{fallbackLabel}</span> : null
      }
    >
      <LazyAppContextIdentity
        fallbackLabel={fallbackLabel}
        pageTitle={pageTitle}
        sectionsInline={sectionsInline}
      />
    </Suspense>
  );
}

/** The current app's sections as header tabs. */
export function AppContextSectionsEntry() {
  return (
    <Suspense fallback={null}>
      <LazyAppContextSections />
    </Suspense>
  );
}

/** Lazy-loaded platform module palette publisher for the unified `⌘K` dialog. */
export function PlatformPaletteEntry() {
  return (
    <Suspense fallback={null}>
      <LazyPlatformPaletteSync />
    </Suspense>
  );
}
