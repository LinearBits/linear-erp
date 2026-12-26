import { lazy, Suspense, useCallback, useEffect, useRef, useState } from 'react';
import type { ReactNode } from 'react';
import {
  isFocusModeShortcut,
  isPaletteShortcut,
  useKeyboardShortcuts,
} from './useKeyboardShortcuts';
import { focusableElements } from '../../hooks/useModalDialog';
import type { PreflightTarget } from '../../lib/preflight';
import { useProjectStore, type ProjectState } from '../../store/projectStore';
import { pageFromPathname } from '../app/appNavigation';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import { usePageKeys } from '@erp/components/pageKeys';
import { DialogBoundary, regionFallback } from '../app/RegionBoundary';
import { CanvasWorkspace } from '../canvas/CanvasWorkspace';
import { requestCanvasFocus } from '../canvas/canvasFocus';
import { DesignPanel } from '../design/DesignPanel';
import { InspectorPanel } from '../inspector/InspectorPanel';
import { revealLayersPanel } from '../inspector/LayersPanel';
import { Toolbar } from './Toolbar';
import { PropsDialog } from './PropsDialog';
import {
  commandLetter,
  detectShortcutPlatform,
  formatShortcut,
  isPrintShortcut,
  parseEditorDeepLink,
  stripEditorDeepLink,
} from './editorChrome';
import { goToDestination, isFindShortcut } from './findReplaceModel';
import { StudioToastHost } from './StudioToast';
import { showStudioToast } from './studioToastStore';
import { canCopyImage } from '../../lib/shareExport';
import { copyDesignImage, copyTargetNodeId } from '../export/copyDesignImage';
import { newProduct } from '../products/productList';
import type { ExportIntent } from '../export/exportDialogModel';
import { useCanvasPreferences } from '../canvas/canvasPreferences';

const PLATFORM = detectShortcutPlatform();

const FindReplaceDialog = lazy(() =>
  import('./FindReplaceDialog').then((module) => ({ default: module.FindReplaceDialog })),
);
const CommandPalette = lazy(() =>
  import('./StudioTools').then((module) => ({ default: module.CommandPalette })),
);
const PreflightDialog = lazy(() =>
  import('./StudioTools').then((module) => ({ default: module.PreflightDialog })),
);
const ShortcutDialog = lazy(() =>
  import('./StudioTools').then((module) => ({ default: module.ShortcutDialog })),
);
const SheetPreview = lazy(() =>
  import('../sheet/SheetPreview').then((module) => ({
    default: module.SheetPreview,
  })),
);
const ExportDialog = lazy(() =>
  import('../export/ExportDialog').then((module) => ({
    default: module.ExportDialog,
  })),
);
const ImportDialog = lazy(() =>
  import('../products/ImportDialog').then((module) => ({
    default: module.ImportDialog,
  })),
);
const PhotoMatchDialog = lazy(() =>
  import('../products/PhotoMatchDialog').then((module) => ({
    default: module.PhotoMatchDialog,
  })),
);
const ProjectSettingsDialog = lazy(() =>
  import('./ProjectSettingsDialog').then((module) => ({
    default: module.ProjectSettingsDialog,
  })),
);

interface PhotoMatchRequest {
  files: File[];
  onImported?: ((notice: string) => void) | undefined;
}

interface ImportRequest {
  onImported?: ((notice: string) => void) | undefined;
  /** Files dropped on the Products panel; a price list loads as the dialog opens. */
  files?: readonly File[] | undefined;
}

/** Reports an import or photo match that no panel asked for, e.g. from ⌘K. */
function toastNotice(notice: string): void {
  showStudioToast('success', notice);
}

/** What the properties panel shows: the design being edited, the picked elements and designs. */
function inspectorTarget(state: ProjectState): string {
  const designs = state.nodes.filter((node) => node.selected).map((node) => node.id);
  return `${state.editingLabelId ?? ''}:${state.selectedElementIds.join('|')}:${designs.join('|')}`;
}

/** A broken properties panel draws itself again once something else is selected. */
function PropertiesRegion() {
  const target = useProjectStore(inspectorTarget);
  return (
    <PanelBoundary
      what="the properties panel"
      resetKeys={[target]}
      fallback={regionFallback('properties panel')}
    >
      <InspectorPanel />
    </PanelBoundary>
  );
}

interface EditorPageProps {
  banner?: ReactNode | undefined;
  onOpenTemplates(): void;
  onGoHome(): void;
}

export function EditorPage({ banner, onOpenTemplates, onGoHome }: EditorPageProps) {
  const [view, setView] = useState<'design' | 'sheet'>('design');
  const [mobilePanel, setMobilePanel] = useState<'create' | 'properties' | null>(null);
  const [exportOpen, setExportOpen] = useState(false);
  const [exportIntent, setExportIntent] = useState<ExportIntent>();
  const [importRequest, setImportRequest] = useState<ImportRequest | null>(null);
  const [photoMatch, setPhotoMatch] = useState<PhotoMatchRequest | null>(null);
  const [commandOpen, setCommandOpen] = useState(false);
  const [shortcutsOpen, setShortcutsOpen] = useState(false);
  const [preflightOpen, setPreflightOpen] = useState(false);
  const [findOpen, setFindOpen] = useState<boolean>();
  const [settingsOpen, setSettingsOpen] = useState(false);
  const [propsOpen, setPropsOpen] = useState(false);
  const [focusMode, setFocusMode] = useState(false);
  const [brandKitRequest, setBrandKitRequest] = useState(0);
  const [productRequest, setProductRequest] = useState<{
    productId: string;
    isNew?: boolean | undefined;
  } | null>(null);
  const [canvasFocus, setCanvasFocus] = useState<string | null>(null);
  const [testPageRequested, setTestPageRequested] = useState(false);
  const createPanelRef = useRef<HTMLElement>(null);
  const propertiesPanelRef = useRef<HTMLElement>(null);
  const mobileReturnFocusRef = useRef<HTMLElement | null>(null);

  const preferences = useCanvasPreferences();

  const importOpen = importRequest !== null;
  const photoMatchOpen = photoMatch !== null;
  const overlayOpen =
    exportOpen ||
    importOpen ||
    photoMatchOpen ||
    commandOpen ||
    shortcutsOpen ||
    preflightOpen ||
    findOpen ||
    settingsOpen ||
    propsOpen;
  // A side-panel drawer is modal as well, so shortcuts wait for it to close.
  const keysFree = !overlayOpen && mobilePanel === null;
  useKeyboardShortcuts(keysFree);

  const toggleFocus = useCallback(() => {
    setFocusMode((current) => !current);
    setMobilePanel(null);
  }, []);
  const openExport = useCallback(() => {
    setExportIntent(undefined);
    setExportOpen(true);
  }, []);
  const openImport = useCallback(() => setImportRequest({ onImported: toastNotice }), []);
  const importProducts = useCallback(
    (onImported: (notice: string) => void, files?: readonly File[]) =>
      setImportRequest({ onImported, files }),
    [],
  );
  const openPhotoMatch = useCallback(
    () => setPhotoMatch({ files: [], onImported: toastNotice }),
    [],
  );
  const matchPhotos = useCallback(
    (files: File[], onImported: (notice: string) => void) => setPhotoMatch({ files, onImported }),
    [],
  );
  const openPreflight = useCallback(() => setPreflightOpen(true), []);
  const openShortcuts = useCallback(() => setShortcutsOpen(true), []);
  usePageKeys({ '?': { run: openShortcuts, label: 'Studio shortcuts' } }, keysFree);
  const openSettings = useCallback(() => setSettingsOpen(true), []);
  const openProps = useCallback(() => setPropsOpen(true), []);
  const hasDesigns = useProjectStore((state) => state.nodes.length > 0);
  const [copySupported] = useState(() => canCopyImage());
  const copyCurrentDesign = useCallback(() => {
    const { nodes, editingLabelId } = useProjectStore.getState();
    const nodeId = copyTargetNodeId(nodes, editingLabelId);
    if (nodeId) void copyDesignImage(nodeId);
  }, []);
  const printAlignmentTest = useCallback(() => {
    setView('sheet');
    setTestPageRequested(true);
  }, []);
  const clearTestPageRequest = useCallback(() => setTestPageRequested(false), []);
  const openFind = useCallback(() => setFindOpen(true), []);
  const closeFind = useCallback(() => setFindOpen(false), []);
  const openPanel = useCallback((panel: 'create' | 'properties') => {
    setFocusMode(false);
    setMobilePanel(panel);
  }, []);
  const jumpToFix = useCallback((target: PreflightTarget) => {
    setPreflightOpen(false);
    if (target.kind === 'brand') {
      setFocusMode(false);
      setMobilePanel(window.matchMedia('(max-width: 860px)').matches ? 'create' : null);
      setBrandKitRequest(Date.now());
      return;
    }
    if (target.kind === 'product') {
      setFocusMode(false);
      setMobilePanel(window.matchMedia('(max-width: 860px)').matches ? 'create' : null);
      setProductRequest({ productId: target.productId });
      return;
    }
    setFocusMode(false);
    setMobilePanel(null);
    setView('design');
    useProjectStore
      .getState()
      .revealDesign(target.nodeId, target.elementId ? [target.elementId] : []);
    setCanvasFocus(target.nodeId);
  }, []);
  const addProduct = useCallback(() => {
    const productId = useProjectStore.getState().addProduct(newProduct());
    setFocusMode(false);
    setMobilePanel(window.matchMedia('(max-width: 860px)').matches ? 'create' : null);
    setProductRequest({ productId, isNew: true });
  }, []);
  const clearCanvasFocus = useCallback(() => setCanvasFocus(null), []);
  const showLayers = useCallback(() => {
    setFocusMode(false);
    if (window.matchMedia('(max-width: 860px)').matches) setMobilePanel('properties');
    revealLayersPanel();
  }, []);
  const goToMatch = useCallback(
    (nodeId: string, elementId: string) => {
      setFindOpen(false);
      setMobilePanel(null);
      setView('design');
      const store = useProjectStore.getState();
      const destination = goToDestination(store.nodes, nodeId, elementId);
      if (!destination || !store.selectElementInDesign(nodeId, elementId)) return;
      if (destination === 'canvas') {
        requestCanvasFocus({ nodeId, elementId });
        return;
      }
      // A hidden element has no hit box; its Layers row shows the selection.
      requestCanvasFocus({ nodeId });
      showLayers();
    },
    [showLayers],
  );

  useEffect(() => {
    const consumeDeepLink = () => {
      const { pathname, search, hash } = window.location;
      if (pageFromPathname(pathname) !== 'editor') return;
      const link = parseEditorDeepLink(search);
      if (!link) return;
      window.history.replaceState(
        window.history.state,
        '',
        `${pathname}${stripEditorDeepLink(search)}${hash}`,
      );
      setCommandOpen(false);
      setShortcutsOpen(false);
      setPreflightOpen(false);
      setFindOpen(false);
      setSettingsOpen(false);
      setMobilePanel(
        link === 'brand' && window.matchMedia('(max-width: 860px)').matches ? 'create' : null,
      );
      setExportIntent(undefined);
      setExportOpen(link === 'export');
      setImportRequest(link === 'import' ? { onImported: toastNotice } : null);
      setPhotoMatch(null);
      if (link === 'brand') {
        setFocusMode(false);
        setBrandKitRequest(Date.now());
      }
    };
    consumeDeepLink();
    window.addEventListener('popstate', consumeDeepLink);
    return () => window.removeEventListener('popstate', consumeDeepLink);
  }, []);

  useEffect(() => {
    const handleStudioKeys = (event: KeyboardEvent) => {
      const target = event.target;
      const typing =
        target instanceof HTMLElement &&
        (target.isContentEditable ||
          target.tagName === 'INPUT' ||
          target.tagName === 'TEXTAREA' ||
          target.tagName === 'SELECT');
      if (isPrintShortcut(event, PLATFORM)) {
        event.preventDefault();
        if (keysFree) {
          setExportIntent('print');
          setExportOpen(true);
        }
        return;
      }
      if (isPaletteShortcut(event)) {
        event.preventDefault();
        if (keysFree) setCommandOpen(true);
        return;
      }
      if (typing || !keysFree) return;
      if (isFindShortcut(event)) {
        event.preventDefault();
        setFindOpen(true);
      } else if (isFocusModeShortcut(event)) {
        event.preventDefault();
        toggleFocus();
      } else if (
        (event.metaKey || event.ctrlKey) &&
        !event.shiftKey &&
        !event.altKey &&
        commandLetter(event) === 'i'
      ) {
        event.preventDefault();
        setPropsOpen(true);
      }
    };
    document.addEventListener('keydown', handleStudioKeys);
    return () => document.removeEventListener('keydown', handleStudioKeys);
  }, [keysFree, toggleFocus]);

  useEffect(() => {
    if (!mobilePanel) return;
    mobileReturnFocusRef.current =
      document.activeElement instanceof HTMLElement ? document.activeElement : null;
    const frame = window.requestAnimationFrame(() => {
      const panel = mobilePanel === 'create' ? createPanelRef.current : propertiesPanelRef.current;
      if (!panel?.contains(document.activeElement)) panel?.focus();
    });
    const close = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        setMobilePanel(null);
        return;
      }
      if (event.key !== 'Tab') return;
      const panel = mobilePanel === 'create' ? createPanelRef.current : propertiesPanelRef.current;
      if (!panel) return;
      const focusable = focusableElements(panel);
      if (focusable.length === 0) {
        event.preventDefault();
        panel.focus();
        return;
      }
      const first = focusable[0];
      const last = focusable[focusable.length - 1];
      if (event.shiftKey && document.activeElement === first) {
        event.preventDefault();
        last!.focus();
      } else if (!event.shiftKey && document.activeElement === last) {
        event.preventDefault();
        first!.focus();
      }
    };
    document.addEventListener('keydown', close);
    return () => {
      window.cancelAnimationFrame(frame);
      document.removeEventListener('keydown', close);
      mobileReturnFocusRef.current?.focus();
      mobileReturnFocusRef.current = null;
    };
  }, [mobilePanel]);

  return (
    <div
      className={`editor${focusMode ? ' is-focus-mode' : ''}${preferences.compactMode ? ' is-compact-mode' : ''}`}
    >
      <Toolbar
        view={view}
        onViewChange={setView}
        onOpenExport={openExport}
        onOpenTemplates={onOpenTemplates}
        onOpenCommand={() => setCommandOpen(true)}
        onOpenPreflight={openPreflight}
        onOpenSettings={openSettings}
        onGoHome={onGoHome}
        focusMode={focusMode}
        onToggleFocus={toggleFocus}
        mobilePanel={mobilePanel}
        onToggleMobilePanel={(panel) => {
          // Focus mode hides both panels, so a drawer would open invisibly.
          setFocusMode(false);
          setMobilePanel((current) => (current === panel ? null : panel));
        }}
      />
      {banner}
      <div className="editor__body">
        {mobilePanel ? (
          <button
            tabIndex={0}
            type="button"
            className="editor__panel-backdrop"
            aria-label="Close side panel"
            onClick={() => setMobilePanel(null)}
          />
        ) : null}
        <aside
          ref={createPanelRef}
          className={`editor__panel editor__panel--left${mobilePanel === 'create' ? ' is-mobile-open' : ''}`}
          role={mobilePanel === 'create' ? 'dialog' : undefined}
          aria-modal={mobilePanel === 'create' ? true : undefined}
          aria-label={mobilePanel === 'create' ? 'Create panel' : 'Create'}
          aria-hidden={mobilePanel === 'properties' ? true : undefined}
          tabIndex={mobilePanel === 'create' ? -1 : undefined}
        >
          <PanelBoundary what="the create panel" fallback={regionFallback('create panel')}>
            <DesignPanel
              onOpenImport={importProducts}
              onMatchPhotos={matchPhotos}
              onOpenTemplates={onOpenTemplates}
              brandKitRequest={brandKitRequest}
              productRequest={productRequest}
            />
          </PanelBoundary>
        </aside>
        <section
          className="editor__canvas"
          aria-label={view === 'design' ? 'Design canvas' : 'Print sheet'}
          aria-hidden={mobilePanel !== null ? true : undefined}
        >
          {view === 'design' ? (
            <PanelBoundary what="the design canvas" fallback={regionFallback('canvas')}>
              <CanvasWorkspace
                focusMode={focusMode}
                focusNodeId={canvasFocus}
                onFocusedNode={clearCanvasFocus}
              />
            </PanelBoundary>
          ) : (
            <PanelBoundary what="the print sheet" fallback={regionFallback('print sheet')}>
              <Suspense fallback={<p role="status">Loading print sheet…</p>}>
                <SheetPreview
                  testPageRequested={testPageRequested}
                  onTestPageRequestHandled={clearTestPageRequest}
                />
              </Suspense>
            </PanelBoundary>
          )}
        </section>
        <aside
          ref={propertiesPanelRef}
          className={`editor__panel editor__panel--right${mobilePanel === 'properties' ? ' is-mobile-open' : ''}`}
          role={mobilePanel === 'properties' ? 'dialog' : undefined}
          aria-modal={mobilePanel === 'properties' ? true : undefined}
          aria-label={mobilePanel === 'properties' ? 'Properties panel' : 'Properties'}
          aria-hidden={mobilePanel === 'create' ? true : undefined}
          tabIndex={mobilePanel === 'properties' ? -1 : undefined}
        >
          <PropertiesRegion />
        </aside>
      </div>
      {exportOpen ? (
        <DialogBoundary name="Export" onClose={() => setExportOpen(false)}>
          <Suspense fallback={null}>
            <ExportDialog open intent={exportIntent} onClose={() => setExportOpen(false)} />
          </Suspense>
        </DialogBoundary>
      ) : null}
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
      {commandOpen ? (
        <DialogBoundary name="Command palette" onClose={() => setCommandOpen(false)}>
          <Suspense fallback={null}>
            <CommandPalette
              open
              focusMode={focusMode}
              onClose={() => setCommandOpen(false)}
              onOpenExport={openExport}
              onCopyDesignImage={hasDesigns && copySupported ? copyCurrentDesign : undefined}
              onPrintAlignmentTest={printAlignmentTest}
              onAddProduct={addProduct}
              onOpenImport={openImport}
              onOpenPhotoMatch={openPhotoMatch}
              onOpenTemplates={onOpenTemplates}
              onOpenPreflight={openPreflight}
              onOpenShortcuts={openShortcuts}
              onOpenFind={openFind}
              onOpenSettings={openSettings}
              onOpenProps={openProps}
              onGoHome={onGoHome}
              onToggleFocus={toggleFocus}
              onSetView={setView}
              onOpenPanel={openPanel}
              onShowLayers={showLayers}
            />
          </Suspense>
        </DialogBoundary>
      ) : null}
      {findOpen !== undefined ? (
        <DialogBoundary name="Find and replace" onClose={closeFind}>
          <Suspense fallback={null}>
            <FindReplaceDialog open={findOpen} onClose={closeFind} onGoTo={goToMatch} />
          </Suspense>
        </DialogBoundary>
      ) : null}
      {shortcutsOpen ? (
        <DialogBoundary name="Keyboard shortcuts" onClose={() => setShortcutsOpen(false)}>
          <Suspense fallback={null}>
            <ShortcutDialog open onClose={() => setShortcutsOpen(false)} />
          </Suspense>
        </DialogBoundary>
      ) : null}
      <PropsDialog open={propsOpen} onClose={() => setPropsOpen(false)} />
      {settingsOpen ? (
        <DialogBoundary name="Project settings" onClose={() => setSettingsOpen(false)}>
          <Suspense fallback={null}>
            <ProjectSettingsDialog open onClose={() => setSettingsOpen(false)} />
          </Suspense>
        </DialogBoundary>
      ) : null}
      {preflightOpen ? (
        <DialogBoundary name="Check before printing" onClose={() => setPreflightOpen(false)}>
          <Suspense fallback={null}>
            <PreflightDialog
              open
              onClose={() => setPreflightOpen(false)}
              onExport={openExport}
              onJump={jumpToFix}
            />
          </Suspense>
        </DialogBoundary>
      ) : null}
      <div className="editor__print-note">
        <h1>Print from the Export dialog</h1>
        <p>
          Printing the page captures the editor screen, not your designs at their true size. Close
          this preview, then press {formatShortcut('mod+p', PLATFORM)} or open Export and choose
          Print sheet.
        </p>
      </div>
      <StudioToastHost />
    </div>
  );
}
