import {
  Fragment,
  useCallback,
  useEffect,
  useId,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from 'react';
import type { CSSProperties, JSX } from 'react';
import {
  ClipboardCopy,
  Crosshair,
  Download,
  FileDown,
  FileSpreadsheet,
  FlipHorizontal2,
  House,
  Images,
  Info,
  Keyboard,
  Layers,
  LayoutTemplate,
  Maximize2,
  Minimize2,
  PackagePlus,
  PaintBucket,
  PanelLeft,
  PanelRight,
  Pipette,
  Printer,
  Replace,
  Search,
  SearchX,
  Settings,
  Shapes,
  ShieldCheck,
  SquareStack,
  Type,
} from 'lucide-react';
import { useModalDialog } from '../../hooks/useModalDialog';
import { designDisplayName, MINIMAP_HIDDEN_QUERY } from '../canvas/canvasChrome';
import { useCanvasPreferences } from '../canvas/canvasPreferences';
import { useProjectStore } from '../../store/projectStore';
import { downloadProductsCsv } from '../products/productsExport';
import {
  activeDesignId,
  detectShortcutPlatform,
  formatShortcut,
  MIRROR_LABEL,
  PALETTE_RETURN_FOCUS,
  rankCommands,
} from './editorChrome';
import {
  copySelectionStyle,
  copyStyleBlocker,
  editingSelection,
  pasteSelectionStyle,
  pasteStyleBlocker,
  selectSameBlocker,
  selectSameInDesign,
  selectSameSummary,
} from './selectionCommands';
import {
  arrangeCommands,
  canvasViewCommands,
  paletteEscape,
  paletteReturnTarget,
  SECTION_ORDER,
  type DesignSelection,
  type StudioCommand,
} from './studioCommands';
import './studioTools.css';

export { PreflightDialog } from './PreflightDialog';
export { ShortcutDialog } from './ShortcutDialog';

const PLATFORM = detectShortcutPlatform();

interface CommandPaletteProps {
  open: boolean;
  focusMode: boolean;
  onClose(): void;
  onOpenExport(): void;
  /** Absent where the design can't be copied (no designs, or no image clipboard). */
  onCopyDesignImage?: (() => void) | undefined;
  onPrintAlignmentTest(): void;
  /** Adds a blank product and opens it in the Products panel. */
  onAddProduct(): void;
  onOpenImport(): void;
  onOpenPhotoMatch(): void;
  onOpenTemplates(): void;
  onOpenPreflight(): void;
  onOpenShortcuts(): void;
  onOpenFind(): void;
  onOpenSettings?: (() => void) | undefined;
  onOpenProps(): void;
  onGoHome(): void;
  onToggleFocus(): void;
  onSetView(view: 'design' | 'sheet'): void;
  onOpenPanel(panel: 'create' | 'properties'): void;
  onShowLayers(): void;
}

export function CommandPalette({
  open,
  focusMode,
  onClose,
  onOpenExport,
  onCopyDesignImage,
  onPrintAlignmentTest,
  onAddProduct,
  onOpenImport,
  onOpenPhotoMatch,
  onOpenTemplates,
  onOpenPreflight,
  onOpenShortcuts,
  onOpenFind,
  onOpenSettings,
  onOpenProps,
  onGoHome,
  onToggleFocus,
  onSetView,
  onOpenPanel,
  onShowLayers,
}: CommandPaletteProps): JSX.Element | null {
  // ─── Drag-to-move state ───
  const [dragOffset, setDragOffset] = useState<{ x: number; y: number } | null>(null);
  const [dragPos, setDragPos] = useState<{ left: number; top: number } | null>(null);
  const isDragging = dragOffset !== null;

  const handleDragStart = useCallback((event: React.PointerEvent<HTMLDivElement>) => {
    // Only drag from the search bar chrome, not the input itself
    if ((event.target as HTMLElement).tagName === 'INPUT') return;
    const palette = event.currentTarget.closest<HTMLElement>('.command-palette');
    if (!palette) return;
    event.preventDefault();
    const rect = palette.getBoundingClientRect();
    setDragOffset({ x: event.clientX - rect.left, y: event.clientY - rect.top });
    setDragPos({ left: rect.left, top: rect.top });
    (event.currentTarget as HTMLElement).setPointerCapture(event.pointerId);
  }, []);

  const handleDragMove = useCallback(
    (event: React.PointerEvent<HTMLDivElement>) => {
      if (!dragOffset) return;
      setDragPos({
        left: event.clientX - dragOffset.x,
        top: event.clientY - dragOffset.y,
      });
    },
    [dragOffset],
  );

  const handleDragEnd = useCallback(() => {
    setDragOffset(null);
  }, []);

  // Reset drag position when palette closes/opens
  useLayoutEffect(() => {
    if (!open) {
      setDragPos(null);
      setDragOffset(null);
    }
  }, [open]);

  const editingDesign = useProjectStore((state) => state.editingLabelId !== null);
  const hasProducts = useProjectStore((state) => state.productOrder.length > 0);
  const [query, setQuery] = useState('');
  const [activeIndex, setActiveIndex] = useState(0);
  const inputRef = useRef<HTMLInputElement>(null);
  const listRef = useRef<HTMLDivElement>(null);
  const keyboardMoved = useRef(false);
  // The command that closed the palette; its dialog mounts after the palette
  // has handed focus back, and takes that element as its own return target.
  const handOff = useRef<string | null>(null);
  const dialogRef = useModalDialog<HTMLDivElement>(
    open,
    () => (paletteEscape(query) === 'clear' ? setQuery('') : onClose()),
    inputRef,
    () => (handOff.current ? paletteReturnTarget(handOff.current) : null),
  );
  const baseId = useId();
  const listId = `${baseId}-list`;
  const optionId = (index: number) => `${baseId}-option-${index}`;
  const mirrorTargetId = useProjectStore((state) =>
    activeDesignId(state.editingLabelId, state.nodes),
  );
  const mirrorTargetName = useProjectStore((state) => {
    const node = state.nodes.find((candidate) => candidate.id === mirrorTargetId);
    if (!node) return '';
    const product = node.data.productId ? state.products[node.data.productId] : undefined;
    return designDisplayName(node.data, product);
  });

  // The palette is modal, so the selection it acts on cannot change while open.
  const selection = useMemo(() => (open ? editingSelection() : null), [open]);
  const designs = useMemo<DesignSelection>(() => {
    const { nodes, editingLabelId } = useProjectStore.getState();
    const shown = open ? nodes : [];
    return {
      count: shown.length,
      selected: shown.filter((node) => node.selected).map((node) => node.id),
      editing: shown.some((node) => node.id === editingLabelId) ? editingLabelId : null,
    };
  }, [open]);
  const canvasPreferences = useCanvasPreferences();
  // Phones hide the minimap, so its toggle would do nothing there.
  const phoneLayout = useMemo(
    () => open && typeof window !== 'undefined' && window.matchMedia(MINIMAP_HIDDEN_QUERY).matches,
    [open],
  );

  const commands = useMemo<StudioCommand[]>(
    () => [
      {
        id: 'export',
        section: 'Campaign',
        label: 'Export campaign',
        detail: 'Print-ready PDF, PNG, JPEG, WebP, SVG or ZIP',
        keywords: 'download print image pdf png jpg jpeg webp svg zip',
        icon: Download,
        run: onOpenExport,
        returnFocus: PALETTE_RETURN_FOCUS.export,
      },
      ...(onCopyDesignImage
        ? [
            {
              id: 'copy-image',
              section: 'Campaign' as const,
              label: 'Copy design as image',
              detail: 'A PNG of the current design, ready to paste',
              keywords: 'clipboard paste png picture photo share whatsapp chat email',
              icon: ClipboardCopy,
              run: onCopyDesignImage,
            },
          ]
        : []),
      {
        id: 'alignment-test',
        section: 'Campaign',
        label: 'Download alignment test page',
        detail: 'Check the printer nudge against a label sheet',
        keywords:
          'printer calibrate calibration nudge offset label sheet start slot test print align',
        icon: Crosshair,
        run: onPrintAlignmentTest,
      },
      {
        id: 'add-product',
        section: 'Campaign',
        label: 'Add product',
        detail: 'Start a new product in the Products panel',
        keywords: 'new item create manual hand type price list catalog',
        icon: PackagePlus,
        run: onAddProduct,
        returnFocus: PALETTE_RETURN_FOCUS.createPanel,
      },
      {
        id: 'import',
        section: 'Campaign',
        label: 'Import products from CSV',
        detail: 'Bring in names, prices and barcodes',
        keywords: 'csv spreadsheet excel upload products catalog',
        icon: FileSpreadsheet,
        run: onOpenImport,
        returnFocus: PALETTE_RETURN_FOCUS.importCsv,
      },
      {
        id: 'photos',
        section: 'Campaign',
        label: 'Match product photos',
        detail: 'Attach photos named by barcode, SKU or product name',
        keywords: 'images pictures bulk upload files folder barcode sku',
        icon: Images,
        run: onOpenPhotoMatch,
        returnFocus: PALETTE_RETURN_FOCUS.matchPhotos,
      },
      ...(hasProducts
        ? [
            {
              id: 'export-products',
              section: 'Campaign' as const,
              label: 'Export products as CSV',
              detail: 'Every product, ready to edit and import again',
              keywords: 'download csv spreadsheet excel backup save products catalog price list',
              icon: FileDown,
              run: downloadProductsCsv,
            },
          ]
        : []),
      {
        id: 'find',
        section: 'Campaign',
        label: 'Find and replace',
        detail: 'Text and barcode values in this design or all designs',
        keywords: 'search replace rename typo text words barcode qr literal',
        shortcut: 'mod+shift+f',
        icon: Replace,
        run: onOpenFind,
        returnFocus: PALETTE_RETURN_FOCUS.quickActions,
      },
      {
        id: 'preflight',
        section: 'Campaign',
        label: 'Run campaign preflight',
        detail: 'Check artwork, product data, barcodes and Arabic text',
        keywords:
          'audit quality ready errors checks prices barcode sku duplicate expired offer unit tag arabic digits font',
        icon: ShieldCheck,
        run: onOpenPreflight,
        returnFocus: PALETTE_RETURN_FOCUS.preflight,
      },
      ...(onOpenSettings
        ? [
            {
              id: 'settings',
              section: 'Campaign' as const,
              label: 'Project settings & variables…',
              detail: 'Store name, currency, tax rates, variables and storage backup',
              keywords:
                'settings preferences store currency tax vat rate charm variables dynamic backup storage clear json',
              icon: Settings,
              run: onOpenSettings,
              returnFocus: PALETTE_RETURN_FOCUS.settings,
            },
          ]
        : []),
      ...(mirrorTargetId
        ? [
            {
              id: 'mirror',
              section: 'Campaign' as const,
              label: MIRROR_LABEL,
              detail: mirrorTargetName
                ? `Flip “${mirrorTargetName}” for right-to-left copy`
                : 'Flip this design for right-to-left copy',
              keywords: 'mirror flip reverse rtl arabic right to left horizontal layout design',
              icon: FlipHorizontal2,
              run: () => useProjectStore.getState().mirrorLabel(mirrorTargetId),
            },
          ]
        : []),
      {
        id: 'copy-style',
        section: 'Selection',
        label: 'Copy style',
        detail: 'Take the look of the selected element',
        keywords: 'format painter eyedropper typography font colour fill',
        shortcut: 'mod+alt+c',
        icon: Pipette,
        blocked: copyStyleBlocker(selection),
        run: () => copySelectionStyle(selection),
      },
      {
        id: 'paste-style',
        section: 'Selection',
        label: 'Paste style',
        detail: 'Apply the copied look to the selected elements',
        keywords: 'format painter apply typography font colour fill match',
        shortcut: 'mod+alt+v',
        icon: PaintBucket,
        blocked: pasteStyleBlocker(selection),
        run: () => pasteSelectionStyle(selection),
      },
      {
        id: 'select-same-type',
        section: 'Selection',
        label: 'Select same type',
        detail: selectSameSummary(selection, 'type'),
        keywords: 'similar matching kind all elements',
        icon: Shapes,
        blocked: selectSameBlocker(selection, 'type'),
        run: () => selectSameInDesign(selection, 'type'),
      },
      {
        id: 'select-same-font',
        section: 'Selection',
        label: 'Select same font',
        detail: selectSameSummary(selection, 'font'),
        keywords: 'similar matching typeface text price all',
        icon: Type,
        blocked: selectSameBlocker(selection, 'font'),
        run: () => selectSameInDesign(selection, 'font'),
      },
      ...arrangeCommands(selection, designs),
      {
        id: 'design',
        section: 'View',
        label: 'Open design view',
        detail: 'Return to the editable campaign canvas',
        keywords: 'canvas artwork edit',
        icon: SquareStack,
        run: () => onSetView('design'),
      },
      {
        id: 'print',
        section: 'View',
        label: 'Open print sheet',
        detail: 'Preview tiled printer output',
        keywords: 'sheet page print copies',
        icon: Printer,
        run: () => onSetView('sheet'),
      },
      {
        id: 'focus',
        section: 'View',
        label: focusMode ? 'Exit focus mode' : 'Enter focus mode',
        detail: focusMode ? 'Restore editing panels' : 'Maximise the canvas',
        keywords: 'presentation clean full screen canvas',
        shortcut: 'f',
        icon: focusMode ? Minimize2 : Maximize2,
        run: onToggleFocus,
      },
      {
        id: 'create',
        section: 'View',
        label: 'Open Create panel',
        detail: 'Photos, offer details, ad blocks and badges',
        keywords: 'sidebar left blocks product badges halal organic ramadan eid arabic bilingual',
        icon: PanelLeft,
        run: () => onOpenPanel('create'),
        returnFocus: PALETTE_RETURN_FOCUS.createPanel,
      },
      {
        id: 'properties',
        section: 'View',
        label: 'Open Properties panel',
        detail: 'Edit the current selection',
        keywords: 'inspector sidebar right style',
        icon: PanelRight,
        run: () => onOpenPanel('properties'),
        returnFocus: PALETTE_RETURN_FOCUS.propertiesPanel,
      },
      ...(editingDesign
        ? [
            {
              id: 'layers',
              section: 'View' as const,
              label: 'Show layers',
              detail: 'Select, reorder, rename, lock or hide elements',
              keywords: 'layer list stack order z-index elements hide lock',
              icon: Layers,
              run: onShowLayers,
              returnFocus: PALETTE_RETURN_FOCUS.propertiesPanel,
            },
          ]
        : []),
      ...canvasViewCommands(designs, canvasPreferences, {
        minimap: !phoneLayout,
        onSetView,
      }),
      {
        id: 'home',
        section: 'Go to',
        label: 'Go to dashboard',
        detail: 'Recent projects and quick starts',
        keywords: 'home projects back start',
        icon: House,
        run: onGoHome,
      },
      {
        id: 'templates',
        section: 'Go to',
        label: 'Browse templates',
        detail: 'Grocery, fashion, sale and sign layouts',
        keywords: 'gallery starter layout design',
        icon: LayoutTemplate,
        run: onOpenTemplates,
      },
      {
        id: 'props',
        section: 'View',
        label: 'Element properties…',
        detail: 'View and edit position, size and metadata of the selection',
        keywords:
          'properties inspector info metadata id name position size dimensions transform object',
        shortcut: 'mod+i',
        icon: Info,
        blocked: !editingDesign ? 'Edit a design to inspect elements' : null,
        run: onOpenProps,
        returnFocus: PALETTE_RETURN_FOCUS.propertiesPanel,
      },
      {
        id: 'shortcuts',
        section: 'Help',
        label: 'Keyboard shortcuts',
        detail: 'View the complete productivity map',
        keywords: 'help keys commands reference',
        shortcut: '?',
        icon: Keyboard,
        run: onOpenShortcuts,
        returnFocus: PALETTE_RETURN_FOCUS.quickActions,
      },
    ],
    [
      canvasPreferences,
      designs,
      editingDesign,
      focusMode,
      hasProducts,
      mirrorTargetId,
      mirrorTargetName,
      onAddProduct,
      onCopyDesignImage,
      onGoHome,
      onOpenExport,
      onOpenFind,
      onOpenImport,
      onOpenPanel,
      onOpenPhotoMatch,
      onOpenPreflight,
      onOpenProps,
      onOpenSettings,
      onOpenShortcuts,
      onOpenTemplates,
      onPrintAlignmentTest,
      onSetView,
      onShowLayers,
      onToggleFocus,
      phoneLayout,
      selection,
    ],
  );

  const searching = query.trim().length > 0;
  const filtered = useMemo(() => {
    if (searching) return rankCommands(commands, query);
    return SECTION_ORDER.flatMap((section) =>
      commands.filter((command) => command.section === section),
    );
  }, [commands, query, searching]);

  // Before paint, so a reopened palette never shows or appends to the last query.
  useLayoutEffect(() => {
    if (!open) return;
    handOff.current = null;
    setQuery('');
    setActiveIndex(0);
  }, [open]);

  useEffect(() => setActiveIndex(0), [query]);

  useEffect(() => {
    if (!keyboardMoved.current) return;
    keyboardMoved.current = false;
    document
      .getElementById(`${baseId}-option-${activeIndex}`)
      ?.scrollIntoView({ block: 'nearest' });
  }, [activeIndex, baseId]);

  if (!open) return null;

  const run = (command: StudioCommand) => {
    if (command.blocked) return;
    handOff.current = command.returnFocus ?? null;
    onClose();
    command.run();
  };

  const move = (delta: number) => {
    keyboardMoved.current = true;
    setActiveIndex((index) =>
      filtered.length === 0 ? 0 : (index + delta + filtered.length) % filtered.length,
    );
  };

  const active = filtered[activeIndex];

  return (
    <div
      className={`dialog-backdrop command-palette__backdrop${isDragging ? ' is-dragging' : ''}`}
      onMouseDown={(event) => {
        if (!isDragging && event.target === event.currentTarget) onClose();
      }}
    >
      <div
        ref={dialogRef}
        className={`command-palette${isDragging ? ' is-dragging' : ''}`}
        role="dialog"
        aria-modal="true"
        aria-label="Quick actions"
        tabIndex={-1}
        style={dragPos ? ({ left: dragPos.left, top: dragPos.top } as CSSProperties) : undefined}
      >
        <div
          className="command-palette__search"
          onPointerDown={handleDragStart}
          onPointerMove={handleDragMove}
          onPointerUp={handleDragEnd}
        >
          <Search size={18} aria-hidden="true" />
          <input
            ref={inputRef}
            value={query}
            placeholder="Search actions…"
            aria-label="Search actions"
            role="combobox"
            aria-expanded="true"
            aria-controls={listId}
            aria-autocomplete="list"
            aria-activedescendant={active ? optionId(activeIndex) : undefined}
            autoComplete="off"
            spellCheck={false}
            onChange={(event) => setQuery(event.target.value)}
            onKeyDown={(event) => {
              if (event.key === 'ArrowDown') {
                event.preventDefault();
                move(1);
              } else if (event.key === 'ArrowUp') {
                event.preventDefault();
                move(-1);
              } else if (event.key === 'Home' && filtered.length > 0) {
                event.preventDefault();
                keyboardMoved.current = true;
                setActiveIndex(0);
              } else if (event.key === 'End' && filtered.length > 0) {
                event.preventDefault();
                keyboardMoved.current = true;
                setActiveIndex(filtered.length - 1);
              } else if (event.key === 'Enter' && active) {
                event.preventDefault();
                run(active);
              } else if (event.key === 'Tab') {
                event.preventDefault();
              }
            }}
          />
          <kbd>{formatShortcut('mod+k', PLATFORM)}</kbd>
        </div>
        <div
          ref={listRef}
          id={listId}
          className="command-palette__list"
          role="listbox"
          aria-label="Actions"
        >
          {filtered.map((command, index) => {
            const Icon = command.icon;
            const heading =
              !searching && (index === 0 || filtered[index - 1]!.section !== command.section);
            return (
              <Fragment key={command.id}>
                {heading ? (
                  <div className="command-palette__section" role="presentation">
                    {command.section}
                  </div>
                ) : null}
                <button
                  type="button"
                  id={optionId(index)}
                  role="option"
                  tabIndex={-1}
                  aria-selected={index === activeIndex}
                  aria-disabled={command.blocked ? true : undefined}
                  className={`${index === activeIndex ? 'is-active' : ''}${
                    command.blocked ? ' is-disabled' : ''
                  }`}
                  onMouseMove={() => {
                    if (index !== activeIndex) setActiveIndex(index);
                  }}
                  onClick={() => run(command)}
                >
                  <span className="command-palette__icon" aria-hidden="true">
                    <Icon size={16} />
                  </span>
                  <span className="command-palette__text">
                    <strong>{command.label}</strong>
                    <small>{command.blocked ?? command.detail}</small>
                  </span>
                  {command.shortcut ? (
                    <kbd>{formatShortcut(command.shortcut, PLATFORM)}</kbd>
                  ) : null}
                </button>
              </Fragment>
            );
          })}
          {filtered.length === 0 ? (
            <div className="command-palette__empty" role="presentation">
              <span className="empty-state__icon" aria-hidden="true">
                <SearchX size={18} />
              </span>
              <strong>No actions match “{query.trim()}”</strong>
              <span>Try “export”, “print” or “templates”.</span>
            </div>
          ) : null}
        </div>
        <footer className="command-palette__footer" aria-hidden="true">
          <span>
            <kbd>↑</kbd>
            <kbd>↓</kbd> Navigate
          </span>
          <span>
            <kbd>↵</kbd> Run
          </span>
          <span>
            <kbd>Esc</kbd> Close
          </span>
        </footer>
      </div>
    </div>
  );
}
