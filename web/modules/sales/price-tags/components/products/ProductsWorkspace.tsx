import { lazy, Suspense, useCallback, useState } from 'react';
import type { JSX, ReactNode } from 'react';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import { useQueryText } from '@erp/hooks/useQueryParam';
import { DialogBoundary, regionFallback } from '../app/RegionBoundary';
import { StudioToastHost } from '../editor/StudioToast';
import { ProductsPanel } from './ProductsPanel';

const ImportDialog = lazy(() =>
  import('./ImportDialog').then((module) => ({
    default: module.ImportDialog,
  })),
);
const PhotoMatchDialog = lazy(() =>
  import('./PhotoMatchDialog').then((module) => ({
    default: module.PhotoMatchDialog,
  })),
);

interface ImportRequest {
  onImported: (notice: string) => void;
  files?: readonly File[] | undefined;
}

interface PhotoMatchRequest {
  files: File[];
  onImported: (notice: string) => void;
}

/**
 * The open project's product list on a page of its own: the studio's
 * products panel at full width, with the CSV import and photo matching it
 * opens in the editor.
 */
export function ProductsWorkspace({ banner }: { banner?: ReactNode | undefined }): JSX.Element {
  const [importRequest, setImportRequest] = useState<ImportRequest | null>(null);
  const [photoMatch, setPhotoMatch] = useState<PhotoMatchRequest | null>(null);
  const [search, setSearch] = useQueryText('q');
  const openImport = useCallback(
    (onImported: (notice: string) => void, files?: readonly File[]) =>
      setImportRequest({ onImported, files }),
    [],
  );
  const matchPhotos = useCallback(
    (files: File[], onImported: (notice: string) => void) => setPhotoMatch({ files, onImported }),
    [],
  );

  return (
    <div className="products-page">
      {banner}
      <div className="products-page__panel panel">
        <PanelBoundary what="the products list" fallback={regionFallback('products list')}>
          <ProductsPanel
            onOpenImport={openImport}
            onMatchPhotos={matchPhotos}
            searchState={[search, setSearch]}
            pageKeys
          />
        </PanelBoundary>
      </div>
      {importRequest ? (
        <DialogBoundary name="Import products" onClose={() => setImportRequest(null)}>
          <Suspense fallback={null}>
            <ImportDialog
              open
              initialFiles={importRequest.files}
              onImported={importRequest.onImported}
              onClose={() => setImportRequest(null)}
            />
          </Suspense>
        </DialogBoundary>
      ) : null}
      {photoMatch ? (
        <DialogBoundary name="Match photos" onClose={() => setPhotoMatch(null)}>
          <Suspense fallback={null}>
            <PhotoMatchDialog
              open
              initialFiles={photoMatch.files}
              onImported={photoMatch.onImported}
              onClose={() => setPhotoMatch(null)}
            />
          </Suspense>
        </DialogBoundary>
      ) : null}
      <StudioToastHost />
    </div>
  );
}
