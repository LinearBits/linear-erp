import { lazy, Suspense, useCallback, useState, type ReactNode } from 'react';
import { useBackendModuleOn } from '@erp/components/ErpRegistry';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { DialogLoading } from '../components/app/RegionBoundary';
import { CatalogImportContext } from '../components/products/catalogImportContext';

const CatalogImportDialog = lazy(() =>
  import('./CatalogImportDialog').then((module) => ({
    default: module.CatalogImportDialog,
  })),
);

/**
 * Offers "Import from Catalog" to the products panel when the workspace runs
 * the ERP Catalog and the viewer may read its products. Without it the
 * studio's own product list works exactly as before.
 */
export function CatalogImportProvider({ children }: { children: ReactNode }) {
  const backendOn = useBackendModuleOn();
  const can = useErpCan();
  const currency = useErpCurrency();
  const [request, setRequest] = useState<{
    onImported: (notice: string) => void;
  } | null>(null);
  const open = useCallback(
    (onImported: (notice: string) => void) => setRequest({ onImported }),
    [],
  );
  const available = backendOn('catalog') && can('product:view');
  return (
    <CatalogImportContext.Provider value={available ? open : null}>
      {children}
      {request ? (
        <Suspense fallback={<DialogLoading name="Import from Catalog" />}>
          <CatalogImportDialog
            workspaceCurrency={currency}
            tillPricing={backendOn('sales')}
            onImported={request.onImported}
            onClose={() => setRequest(null)}
          />
        </Suspense>
      ) : null}
    </CatalogImportContext.Provider>
  );
}
