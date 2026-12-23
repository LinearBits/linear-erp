import { lazy, Suspense, useEffect, useState } from 'react';
import type { JSX, ReactNode } from 'react';
import { DownloadIcon, PenToolIcon, PrinterIcon } from 'lucide-react';
import { AppHeader } from '../app/AppHeader';
import { navigateTo } from '../app/appNavigation';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import { isBehindModal } from '@erp/components/pageKeys';
import { DialogBoundary, regionFallback } from '../app/RegionBoundary';
import { tooltipProps } from '../app/useTooltip';
import { StudioToastHost } from '../editor/StudioToast';
import { detectShortcutPlatform, isPrintShortcut } from '../editor/editorChrome';
import { SheetPreview } from '../sheet/SheetPreview';
import { useProjectStore } from '../../store/projectStore';
import type { ExportIntent } from './exportDialogModel';

const PLATFORM = detectShortcutPlatform();

const ExportDialog = lazy(() =>
  import('./ExportDialog').then((module) => ({
    default: module.ExportDialog,
  })),
);

/**
 * Print and export for the open project on a page of its own: the label
 * sheet (stock, margins, copies, start slot, printer nudge, marks) with the
 * full export dialog one click away.
 */
export function PrintWorkspace({ banner }: { banner?: ReactNode | undefined }): JSX.Element {
  const hasDesigns = useProjectStore((state) => state.nodes.length > 0);
  const [exportIntent, setExportIntent] = useState<ExportIntent | null | undefined>(null);
  const close = () => setExportIntent(null);
  const dialogOpen = exportIntent !== null;

  // As in the studio, the print shortcut prints the labels at their true size,
  // not a screenshot of this preview, and is held back while a dialog is open.
  useEffect(() => {
    if (!hasDesigns) return;
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.defaultPrevented || !isPrintShortcut(event, PLATFORM)) return;
      event.preventDefault();
      if (!dialogOpen && !isBehindModal()) setExportIntent('print');
    };
    document.addEventListener('keydown', onKeyDown);
    return () => document.removeEventListener('keydown', onKeyDown);
  }, [hasDesigns, dialogOpen]);

  return (
    <div className="print-page">
      <AppHeader
        current="export"
        actions={
          <>
            <button
              type="button"
              className="button button--small"
              tabIndex={0}
              {...tooltipProps('Open the studio')}
              onClick={() => navigateTo('editor')}
            >
              <PenToolIcon size={14} aria-hidden="true" />
              <span>Studio</span>
            </button>
            <button
              type="button"
              className="button button--small"
              disabled={!hasDesigns}
              tabIndex={!hasDesigns ? -1 : 0}
              {...tooltipProps('Print the label sheet', 'mod+p')}
              onClick={() => setExportIntent('print')}
            >
              <PrinterIcon size={14} aria-hidden="true" />
              <span>Print…</span>
            </button>
            <button
              tabIndex={!hasDesigns ? -1 : 0}
              type="button"
              className="button button--small"
              disabled={!hasDesigns}
              onClick={() => setExportIntent(undefined)}
            >
              <DownloadIcon size={14} aria-hidden="true" />
              <span>Export…</span>
            </button>
          </>
        }
      />
      {banner}
      <div className="print-page__sheet">
        <PanelBoundary what="the print sheet" fallback={regionFallback('print sheet')}>
          <SheetPreview />
        </PanelBoundary>
      </div>
      {dialogOpen ? (
        <DialogBoundary name="Export" onClose={close}>
          <Suspense
            fallback={
              <div className="print-page__loading" role="status">
                Opening export settings…
              </div>
            }
          >
            <ExportDialog open intent={exportIntent} onClose={close} />
          </Suspense>
        </DialogBoundary>
      ) : null}
      <StudioToastHost />
    </div>
  );
}
