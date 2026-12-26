import type {
  ProjectSettings,
  Product,
  ResolvedLabel,
  SheetConfig,
  LabelNodeShape,
} from '../../lib/types';
import { getDigitalSize, pixelSizeFor, DIGITAL_SIZES } from '../../catalog/digitalSizes';
import { SHEET_PRESETS, getSheetPreset } from '../../catalog/sheetPresets';
import { timestampSuffix } from '../../lib/download';
import { contentOutsidePrintable, placeLabel } from '../../lib/labelPrinterLayout';
import type { LabelPrintSetup, resolveLabelPrinter } from '../../lib/labelPrinterSetup';
import { pngPixelSize } from '../../lib/pngExport';
import { rasterLabel, type RasterFormat } from '../../lib/rasterFormat';
import { canCopyImage } from '../../lib/shareExport';
import type { SheetItem } from '../../lib/sheetItems';
import { planSheet, sheetPrintOffsetMm } from '../../lib/sheetMath';
import { PAGE_SIZES } from '../../lib/units';
import {
  formatMm,
  needsProductBinding,
  pickStartBlockedReason,
  plural,
  previewPageCount,
  sheetBlockedReason,
  sheetNotices,
  unboundItemCount,
  type SheetNotice,
} from '../sheet/sheetPreviewModel';
import {
  FORMATS,
  PRINTABLE_FORMATS,
  copiesAsImage,
  designNamedEntryCount,
  designNamedNotice,
  droppedCharactersNotice,
  exportFileName,
  exportSpecRows,
  exportSuccessDetail,
  formatExt,
  joinDistinct,
  sheetConfigForFormat,
  shareTitle,
  type ExportFormat,
  type ExportSpecInput,
} from './exportDialogModel';
import {
  describeBatchFailure as _unused,
  largestTrimMm,
  rasterSizeNotice,
} from './exportSizeGuard';
import { EXPORT_DPI_OPTIONS, type ExportPrefs } from './exportPrefs';
import { blankImageSlotCount } from './ExportDialogHelpers';
import { labelPrinterNotices, labelPrinterSpec, placeDesignSizes } from './labelPrinterModel';

void _unused;

export interface ExportDialogMetricsInput {
  open: boolean;
  format: ExportFormat;
  usesScope: boolean;
  usesActiveDesign: boolean;
  nodes: readonly LabelNodeShape[];
  products: Readonly<Record<string, Product>>;
  productOrder: readonly string[];
  sheet: SheetConfig;
  sheetItems: {
    items: readonly SheetItem[];
    designCount: number;
    productsWithCopies: number;
    labelWidthMm: number;
    labelHeightMm: number;
    mixedSizes: boolean;
  } | null;
  items: readonly SheetItem[];
  resolveItem: (item: SheetItem) => ResolvedLabel;
  labelSetup: LabelPrintSetup;
  labelPrinter: ReturnType<typeof resolveLabelPrinter>;
  labelSizes: ReturnType<typeof placeDesignSizes>;
  activeNode: LabelNodeShape | null;
  activeProduct: Product | null;
  activeResolved: ResolvedLabel | null;
  prefs: ExportPrefs;
  raster: RasterFormat;
  settings: ProjectSettings;
  projectName: string;
  checkedDesigns: readonly SheetItem[];
  unprintableCodes: number;
  glyphDesignCount: number;
  edgeDesignCount: number;
  previewPage: number;
  choosingStart: boolean;
}

/** Computes layout plan, preflight notices, specs, captions, and gating flags for ExportDialog. */
export function computeExportDialogMetrics(input: ExportDialogMetricsInput) {
  const {
    open,
    format,
    usesScope,
    usesActiveDesign,
    nodes,
    productOrder,
    sheet,
    sheetItems,
    items,
    resolveItem,
    labelSetup,
    labelPrinter,
    labelSizes,
    activeNode,
    activeProduct,
    activeResolved,
    prefs,
    raster,
    settings,
    projectName,
    checkedDesigns,
    unprintableCodes,
    glyphDesignCount,
    edgeDesignCount,
    previewPage,
    choosingStart,
  } = input;

  const { dpi, transparent, digitalSizeId, zipItemFormat, quality } = prefs;
  const digitalSize = getDigitalSize(digitalSizeId) ?? DIGITAL_SIZES[0]!;
  const digitalFit =
    activeResolved && format === 'social' ? pixelSizeFor(digitalSize, activeResolved) : null;
  const pixelSize = activeResolved ? pngPixelSize(activeResolved, dpi) : null;

  const preset = getSheetPreset(sheet.presetId);
  const plan =
    open && format === 'sheet' && sheetItems
      ? planSheet(
          sheet,
          sheetItems.labelWidthMm,
          sheetItems.labelHeightMm,
          sheetItems.items.length,
          preset,
        )
      : null;

  const pagePresets = SHEET_PRESETS.filter((entry) => entry.pageSizeId === sheet.pageSizeId);
  const formatDef = FORMATS[format];
  const labelSize = sheetItems
    ? { widthMm: sheetItems.labelWidthMm, heightMm: sheetItems.labelHeightMm }
    : activeResolved
      ? { widthMm: activeResolved.widthMm, heightMm: activeResolved.heightMm }
      : null;
  const mixedSizes = sheetItems?.mixedSizes ?? false;
  const orientation = preset ? preset.orientation : sheet.orientation;
  const printOffset = sheetPrintOffsetMm(sheet);
  const pageName = PAGE_SIZES[preset?.pageSizeId ?? sheet.pageSizeId]?.name ?? 'Page';

  const zipPixels = format === 'zip' && items[0] ? pngPixelSize(resolveItem(items[0]), dpi) : null;

  const specInput: ExportSpecInput = {
    format,
    itemCount: items.length,
    designCount: sheetItems?.designCount,
    labelSize,
    mixedSizes,
    sheet: plan
      ? {
          pageName,
          orientation,
          widthMm: plan.grid.pageWidthMm,
          heightMm: plan.grid.pageHeightMm,
          columns: plan.grid.columns,
          rows: plan.grid.rows,
          perPage: plan.grid.perPage,
          pageCount: plan.pageCount,
          fits: plan.grid.fits,
          startSlot: plan.startSlot,
          printOffsetMm: printOffset,
        }
      : null,
    labelPrinter:
      format === 'roll'
        ? labelPrinterSpec(labelPrinter.printer, labelPrinter.stock, labelSizes)
        : null,
    pixels:
      format === 'social' && digitalFit
        ? { width: digitalFit.widthPx, height: digitalFit.heightPx }
        : format === 'zip'
          ? zipPixels
          : pixelSize,
    art: digitalFit ? { width: digitalFit.drawWidthPx, height: digitalFit.drawHeightPx } : null,
    dpi,
    zipItemFormat,
    raster,
    quality,
    transparent,
    project: { designs: nodes.length, products: productOrder.length },
    copies: sheetItems
      ? {
          perDesign: sheetConfigForFormat(format, sheet).copiesPerProduct,
          productsWithCopies: sheetItems.productsWithCopies,
        }
      : null,
  };
  const specRows = exportSpecRows(specInput);
  const previewFileName = exportFileName({
    format,
    projectName,
    stamp: timestampSuffix(),
    digitalSizeId: digitalSize.id,
    raster,
  });

  const unboundCount = unboundItemCount(items);
  const missingPhotoDesigns = checkedDesigns
    .map((item) => blankImageSlotCount(item.data, item.product, settings))
    .filter((count) => count > 0);
  const missingPhotoSlots = missingPhotoDesigns.reduce((total, count) => total + count, 0);

  const notices: SheetNotice[] = [];
  if (format === 'sheet' && plan && sheetItems) {
    notices.push(
      ...sheetNotices({
        sheet,
        plan,
        preset,
        labelWidthMm: sheetItems.labelWidthMm,
        labelHeightMm: sheetItems.labelHeightMm,
        itemCount: items.length,
        mixedSizes,
        unboundCount,
      }),
    );
  } else if (format === 'tags' && items.length > 0) {
    if (mixedSizes)
      notices.push({
        id: 'mixed',
        tone: 'info',
        title: 'Sizes vary',
        detail: 'Each page uses its own design’s trim size.',
        actions: [],
      });
    if (unboundCount > 0)
      notices.push({
        id: 'unbound',
        tone: 'info',
        title: `${plural(unboundCount, 'design has', 'designs have')} no product`,
        detail: 'Product fields such as the name and price will print empty.',
        actions: [],
      });
  } else if (
    usesActiveDesign &&
    activeNode &&
    activeProduct === null &&
    needsProductBinding(activeNode.data)
  ) {
    notices.push({
      id: 'unbound',
      tone: 'info',
      title: '1 design has no product',
      detail: 'Product fields such as the name and price will come out empty.',
      actions: [],
    });
  } else if (format === 'zip') {
    const named = designNamedNotice(designNamedEntryCount(items));
    if (named) notices.push({ id: 'unbound', tone: 'info', ...named, actions: [] });
  }
  const photosNotice =
    missingPhotoDesigns.length > 0
      ? {
          id: 'photos',
          tone: 'warning' as const,
          title: `${plural(missingPhotoSlots, 'photo slot is', 'photo slots are')} empty`,
          detail: usesScope
            ? `${plural(missingPhotoDesigns.length, 'design has', 'designs have')} no photo yet. Placeholders aren’t exported, so those areas will be blank — add product photos first.`
            : 'Placeholders aren’t exported, so that area will be blank — add a product photo first.',
          actions: [],
        }
      : null;
  if (photosNotice) notices.push(photosNotice);

  const codesNotice =
    unprintableCodes > 0
      ? {
          id: 'codes',
          tone: 'warning' as const,
          title: `${plural(unprintableCodes, 'barcode or QR code', 'barcodes or QR codes')} won’t print`,
          detail:
            'The value is empty or not valid for the chosen code type, so that area will be blank — fix it in the inspector or the product list first.',
          actions: [],
        }
      : null;
  if (codesNotice) notices.push(codesNotice);

  const sizeNotice = rasterSizeNotice({
    format,
    zipItemFormat,
    dpi,
    dpiOptions: EXPORT_DPI_OPTIONS.map((option) => option.value),
    largestMm: usesActiveDesign
      ? activeNode
        ? {
            widthMm: activeNode.data.size.widthMm,
            heightMm: activeNode.data.size.heightMm,
          }
        : null
      : largestTrimMm(items),
    fixedPx: digitalFit ? { width: digitalFit.widthPx, height: digitalFit.heightPx } : null,
  });
  const sizeNotices = sizeNotice ? [sizeNotice] : [];

  const glyphs = droppedCharactersNotice(glyphDesignCount);
  const glyphsNotice = glyphs
    ? { id: 'glyphs', tone: 'warning' as const, ...glyphs, actions: [] }
    : null;
  if (glyphsNotice) notices.push(glyphsNotice);

  const labelNotices =
    format === 'roll'
      ? [
          ...labelPrinterNotices({
            printer: labelPrinter.printer,
            stock: labelPrinter.stock,
            scaling: labelSetup.scaling,
            sizes: labelSizes,
            itemCount: items.length,
            edgeDesignCount,
            unboundCount,
          }),
          ...(photosNotice ? [photosNotice] : []),
          ...(codesNotice ? [codesNotice] : []),
          ...(glyphsNotice ? [glyphsNotice] : []),
        ]
      : [];

  // A sheet whose designs don't fit would print them cut off at the page edge.
  const sheetBlocked =
    format === 'sheet' && plan ? sheetBlockedReason(plan.grid, items.length) : null;
  const canExport =
    (format === 'json' ||
      (usesScope && items.length > 0) ||
      (usesActiveDesign && activeResolved !== null)) &&
    sheetBlocked === null;

  const actionLabel = `Download ${formatExt(format, raster)}`;
  const copySupported = copiesAsImage(format) && canCopyImage();
  const exportShareTitle = shareTitle({
    format,
    projectName,
    designName: activeNode?.data.name,
    productName: activeProduct?.name,
  });
  const successDetail = exportSuccessDetail(specInput);

  const workingLabel =
    format === 'sheet'
      ? `Laying out ${
          items.length === sheetItems?.designCount
            ? plural(items.length, 'design', 'designs')
            : plural(items.length, 'label', 'labels')
        } on ${plural(plan?.pageCount ?? 1, 'page', 'pages')}…`
      : format === 'roll'
        ? `Rendering ${plural(items.length, 'label', 'labels')}…`
        : format === 'tags'
          ? `Rendering ${plural(items.length, 'page', 'pages')}…`
          : format === 'zip'
            ? `Rendering ${plural(items.length, 'file', 'files')}…`
            : format === 'json'
              ? 'Packing the project…'
              : 'Rendering the design…';

  const pageCount =
    format === 'sheet' && plan
      ? previewPageCount(plan)
      : format === 'tags' || format === 'roll'
        ? items.length
        : 0;
  const safePreviewPage = Math.max(0, Math.min(previewPage, Math.max(0, pageCount - 1)));
  // A label printer feeds one label per page, and the dialog calls them labels.
  const pagerNoun = format === 'roll' ? 'label' : 'page';
  const pickBlockedReason = plan ? pickStartBlockedReason(plan.grid, items.length) : null;
  const canPickStart = plan !== null && pickBlockedReason === null;
  const pickingStart = choosingStart && format === 'sheet' && canPickStart && safePreviewPage === 0;

  const stageCaption = pickingStart
    ? 'Click the first label to print. Esc cancels.'
    : format === 'sheet' && plan
      ? `${pageName} ${orientation} · ${formatMm(plan.grid.pageWidthMm)} × ${formatMm(plan.grid.pageHeightMm)} mm`
      : (format === 'tags' || format === 'roll') && items[safePreviewPage]
        ? joinDistinct([
            items[safePreviewPage].data.name,
            items[safePreviewPage].product?.name,
            format === 'roll' ? 'dashed line marks the printable area' : null,
          ])
        : usesActiveDesign && activeNode
          ? joinDistinct([activeNode.data.name, activeProduct?.name])
          : format === 'zip'
            ? `${plural(items.length, 'file', 'files')} · ${zipItemFormat === 'pdf' ? 'PDF' : rasterLabel(raster)}`
            : format === 'json'
              ? 'Everything needed to reopen this project'
              : '';

  return {
    digitalSize,
    digitalFit,
    pixelSize,
    preset,
    plan,
    pagePresets,
    formatDef,
    orientation,
    printOffset,
    specRows,
    previewFileName,
    notices,
    sizeNotices,
    labelNotices,
    sheetBlocked,
    canExport,
    actionLabel,
    copySupported,
    exportShareTitle,
    successDetail,
    workingLabel,
    pageCount,
    safePreviewPage,
    pagerNoun,
    pickBlockedReason,
    canPickStart,
    pickingStart,
    stageCaption,
    isPrintable: PRINTABLE_FORMATS.has(format),
  };
}

export function countEdgeDesigns(
  format: ExportFormat,
  checkedDesigns: readonly SheetItem[],
  resolveItem: (item: SheetItem) => ResolvedLabel,
  stock: ReturnType<typeof resolveLabelPrinter>['stock'],
  labelSetup: LabelPrintSetup,
): number {
  if (format !== 'roll') return 0;
  return checkedDesigns.filter((item) => {
    const resolved = resolveItem(item);
    return contentOutsidePrintable(resolved, placeLabel(stock, resolved, labelSetup));
  }).length;
}
