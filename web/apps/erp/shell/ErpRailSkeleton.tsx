import { hasExplicitAppSidebarBehavior, readAppSidebarBehavior } from '@/shell/chrome';
import {
  UNIFIED_RAIL_COLLAPSED_W as ERP_RAIL_COLLAPSED_W,
  UNIFIED_RAIL_EXPANDED_W as ERP_RAIL_EXPANDED_W,
} from '@/lib/chrome/unifiedRail';
import { useMediaQuery } from '@/lib/utils/useMediaQuery';
import { useErpPrefs } from '@erp/hooks/useErpPrefs';

export { ERP_RAIL_EXPANDED_W };

export function useCompactErpRail(): boolean {
  return useMediaQuery('(min-width: 768px) and (max-width: 1023px)');
}

/**
 * Holds the unified rail's width while its chunk loads, so the page beside it
 * does not paint full-width and then jump. In `'expandable'` (default) and
 * `'closed'` modes only the 48px icon rail is reserved in layout flow; only
 * pinned `'open'` reserves the expanded width.
 */
export function ErpRailSkeleton({
  mobileOpen = false,
  defaultCollapsed = false,
}: {
  readonly mobileOpen?: boolean;
  readonly defaultCollapsed?: boolean | undefined;
}) {
  const prefs = useErpPrefs();
  const compact = useCompactErpRail();
  if (mobileOpen) return null;
  const behavior = hasExplicitAppSidebarBehavior()
    ? readAppSidebarBehavior()
    : prefs.sidebarBehavior;
  const pinnedOpen = !defaultCollapsed && !compact && behavior === 'open';
  return (
    <div
      aria-hidden="true"
      data-erp-rail-skeleton=""
      style={{ width: pinnedOpen ? ERP_RAIL_EXPANDED_W : ERP_RAIL_COLLAPSED_W }}
      className="hidden h-full shrink-0 border-e border-border-default bg-dash-sidebar md:block"
    />
  );
}
