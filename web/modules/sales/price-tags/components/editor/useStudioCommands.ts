import { useMemo } from 'react';
import {
  ClipboardCopyIcon,
  CrosshairIcon,
  DownloadIcon,
  FileDownIcon,
  FileSpreadsheetIcon,
  FlipHorizontal2Icon,
  HouseIcon,
  ImagesIcon,
  InfoIcon,
  KeyboardIcon,
  LayersIcon,
  LayoutTemplateIcon,
  Maximize2Icon,
  Minimize2Icon,
  PackagePlusIcon,
  PaintBucketIcon,
  PanelLeftIcon,
  PanelRightIcon,
  PipetteIcon,
  PrinterIcon,
  ReplaceIcon,
  SettingsIcon,
  ShapesIcon,
  ShieldCheckIcon,
  SquareStackIcon,
  TypeIcon,
} from 'lucide-react';
import type { CanvasPreferences } from '../canvas/canvasPreferences';
import { importChunk } from '../../lib/chunkLoad';
import { useProjectStore } from '../../store/projectStore';
import { MIRROR_LABEL, PALETTE_RETURN_FOCUS } from './editorChrome';
import {
  copySelectionStyle,
  copyStyleBlocker,
  pasteSelectionStyle,
  pasteStyleBlocker,
  selectSameBlocker,
  selectSameInDesign,
  selectSameSummary,
  type SelectionTarget as EditingSelection,
} from './selectionCommands';
import {
  arrangeCommands,
  canvasViewCommands,
  type DesignSelection,
  type StudioCommand,
} from './studioCommands';
import { showStudioToast } from './studioToastStore';

export interface StudioCommandsInput {
  focusMode: boolean;
  editingDesign: boolean;
  hasProducts: boolean;
  mirrorTargetId: string | null;
  mirrorTargetName: string;
  selection: EditingSelection | null;
  designs: DesignSelection;
  canvasPreferences: CanvasPreferences;
  phoneLayout: boolean;
  onOpenExport(): void;
  onCopyDesignImage?: (() => void) | undefined;
  onPrintAlignmentTest(): void;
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

export async function exportProductsCsv(): Promise<void> {
  try {
    const { downloadProductsCsv } = await importChunk(() => import('../products/productsExport'));
    downloadProductsCsv();
  } catch (error) {
    showStudioToast(
      'error',
      error instanceof Error && error.message
        ? error.message
        : 'That file couldn’t be saved. Try again.',
    );
  }
}

export function useStudioCommands({
  focusMode,
  editingDesign,
  hasProducts,
  mirrorTargetId,
  mirrorTargetName,
  selection,
  designs,
  canvasPreferences,
  phoneLayout,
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
}: StudioCommandsInput): StudioCommand[] {
  return useMemo<StudioCommand[]>(
    () => [
      {
        id: 'export',
        section: 'Campaign',
        label: 'Export campaign',
        detail: 'Print-ready PDF, PNG, JPEG, WebP, SVG or ZIP',
        keywords: 'download print image pdf png jpg jpeg webp svg zip',
        icon: DownloadIcon,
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
              icon: ClipboardCopyIcon,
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
        icon: CrosshairIcon,
        run: onPrintAlignmentTest,
      },
      {
        id: 'add-product',
        section: 'Campaign',
        label: 'Add product',
        detail: 'Start a new product in the Products panel',
        keywords: 'new item create manual hand type price list catalog',
        icon: PackagePlusIcon,
        run: onAddProduct,
        returnFocus: PALETTE_RETURN_FOCUS.createPanel,
      },
      {
        id: 'import',
        section: 'Campaign',
        label: 'Import products from CSV',
        detail: 'Bring in names, prices and barcodes',
        keywords: 'csv spreadsheet excel upload products catalog',
        icon: FileSpreadsheetIcon,
        run: onOpenImport,
        returnFocus: PALETTE_RETURN_FOCUS.importCsv,
      },
      {
        id: 'photos',
        section: 'Campaign',
        label: 'Match product photos',
        detail: 'Attach photos named by barcode, SKU or product name',
        keywords: 'images pictures bulk upload files folder barcode sku',
        icon: ImagesIcon,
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
              icon: FileDownIcon,
              run: () => void exportProductsCsv(),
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
        icon: ReplaceIcon,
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
        icon: ShieldCheckIcon,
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
              icon: SettingsIcon,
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
              icon: FlipHorizontal2Icon,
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
        icon: PipetteIcon,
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
        icon: PaintBucketIcon,
        blocked: pasteStyleBlocker(selection),
        run: () => pasteSelectionStyle(selection),
      },
      {
        id: 'select-same-type',
        section: 'Selection',
        label: 'Select same type',
        detail: selectSameSummary(selection, 'type'),
        keywords: 'similar matching kind all elements',
        icon: ShapesIcon,
        blocked: selectSameBlocker(selection, 'type'),
        run: () => selectSameInDesign(selection, 'type'),
      },
      {
        id: 'select-same-font',
        section: 'Selection',
        label: 'Select same font',
        detail: selectSameSummary(selection, 'font'),
        keywords: 'similar matching typeface text price all',
        icon: TypeIcon,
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
        icon: SquareStackIcon,
        run: () => onSetView('design'),
      },
      {
        id: 'print',
        section: 'View',
        label: 'Open print sheet',
        detail: 'Preview tiled printer output',
        keywords: 'sheet page print copies',
        icon: PrinterIcon,
        run: () => onSetView('sheet'),
      },
      {
        id: 'focus',
        section: 'View',
        label: focusMode ? 'Exit focus mode' : 'Enter focus mode',
        detail: focusMode ? 'Restore editing panels' : 'Maximise the canvas',
        keywords: 'presentation clean full screen canvas',
        shortcut: 'f',
        icon: focusMode ? Minimize2Icon : Maximize2Icon,
        run: onToggleFocus,
      },
      {
        id: 'create',
        section: 'View',
        label: 'Open Create panel',
        detail: 'Photos, offer details, ad blocks and badges',
        keywords: 'sidebar left blocks product badges halal organic ramadan eid arabic bilingual',
        icon: PanelLeftIcon,
        run: () => onOpenPanel('create'),
        returnFocus: PALETTE_RETURN_FOCUS.createPanel,
      },
      {
        id: 'properties',
        section: 'View',
        label: 'Open Properties panel',
        detail: 'Edit the current selection',
        keywords: 'inspector sidebar right style',
        icon: PanelRightIcon,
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
              icon: LayersIcon,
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
        icon: HouseIcon,
        run: onGoHome,
      },
      {
        id: 'templates',
        section: 'Go to',
        label: 'Browse templates',
        detail: 'Grocery, fashion, sale and sign layouts',
        keywords: 'gallery starter layout design',
        icon: LayoutTemplateIcon,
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
        icon: InfoIcon,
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
        icon: KeyboardIcon,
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
}
