import { Suspense, lazy } from 'react';

const ErpRouterShell = lazy(() =>
  import('@erp/shell/ErpRouterShell').then((m) => ({ default: m.ErpRouterShell })),
);

/**
 * The `/erp` route: Linear ERP, imported from linear-erp and rebuilt on
 * Learn's foundation. Delegates lazily to `ErpRouterShell` so the boot
 * router's preload table stays minimal.
 */
export function ErpApp() {
  return (
    <Suspense
      fallback={
        <div className="p-8 text-center text-sm text-ink3" role="status">
          Loading Linear ERP…
        </div>
      }
    >
      <ErpRouterShell />
    </Suspense>
  );
}
