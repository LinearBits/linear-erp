import type {
  BarcodeElement,
  Mm,
  Product,
  QrElement,
  ResolvedModulesPrimitive,
  ResolvedPrimitive,
} from '../../types';
import { SYMBOLOGY_LAYOUT } from '../barcode';
import { codeSourceValue, encodeElementBarcode } from '../codeSource';
import { encodeQr, qrModuleRects } from '../qr';
import { CAPTION_TRACKING_EM } from '../textLayout';
import type { TextMeasurer } from '../textMeasure';

/** The smallest barcode caption drawn; digits that need less are left out. */
export const MIN_CAPTION_PT = 4;

/**
 * The caption size that keeps `text` under the bars: the size the caption's
 * height allows, shrunk to the barcode's width, or null below the floor.
 */
export function barcodeCaptionSize(
  text: string,
  heightSizePt: number,
  widthMm: Mm,
  measurer: TextMeasurer,
): number | null {
  const width = measurer.widthMm(text, {
    fontToken: 'inter',
    weight: 400,
    italic: false,
    sizePt: heightSizePt,
    letterSpacing: CAPTION_TRACKING_EM * 1000,
  });
  const sizePt =
    width > widthMm && width > 0
      ? Math.floor(heightSizePt * (widthMm / width) * 100) / 100
      : heightSizePt;
  return sizePt >= MIN_CAPTION_PT ? sizePt : null;
}

function fallbackBarcode(symbology: BarcodeElement['symbology']): string {
  switch (symbology) {
    case 'EAN8':
      return '96385074';
    case 'UPC':
      return '036000291452';
    case 'CODE128':
      return 'PRICETAG-1042';
    case 'CODE39':
      return 'SKU1042';
    case 'ITF14':
      return '10614141543219';
    default:
      return '6221031492105';
  }
}

export function resolveBarcodeElement(
  element: BarcodeElement,
  product: Product | null,
  preview: boolean,
  measurer: TextMeasurer,
): ResolvedPrimitive[] {
  const raw = codeSourceValue(element.source, element.literal, product);
  const value = raw || (preview ? fallbackBarcode(element.symbology) : '');
  const opacity = element.opacity ?? 1;

  const empty: ResolvedModulesPrimitive = {
    kind: 'modules',
    elementId: element.id,
    frame: element.frame,
    rects: [],
    color: element.color,
    background: element.background,
    opacity,
    error: 'No barcode value',
  };
  if (!value) return [empty];

  const { pattern, error } = encodeElementBarcode(element, value);
  if (!pattern) return [{ ...empty, error: error ?? 'Invalid barcode' }];

  const layout = SYMBOLOGY_LAYOUT[element.symbology];
  const quietLeft = element.quietZone ? layout.quietLeft : 0;
  const quietRight = element.quietZone ? layout.quietRight : 0;
  const totalModules = pattern.totalModules + quietLeft + quietRight;
  const moduleWidth = element.frame.wMm / totalModules;
  const captionHeight = element.showText ? Math.min(element.frame.hMm * 0.24, 4) : 0;
  const barHeight = Math.max(1, element.frame.hMm - captionHeight);
  const bearerMm = Math.min(layout.bearer * moduleWidth, barHeight / 4);

  const rects = pattern.bars.map((bar) => ({
    xMm: element.frame.xMm + (bar.start + quietLeft) * moduleWidth,
    yMm: element.frame.yMm + bearerMm,
    wMm: bar.width * moduleWidth,
    hMm: barHeight - bearerMm * 2,
  }));
  if (bearerMm > 0) {
    for (const yMm of [0, barHeight - bearerMm]) {
      rects.push({
        xMm: element.frame.xMm,
        yMm: element.frame.yMm + yMm,
        wMm: element.frame.wMm,
        hMm: bearerMm,
      });
    }
  }

  // The digits never run past the bars: they shrink to the barcode's width,
  // and are left out (with a warning) where that would make them unreadable.
  const captionPt = element.showText
    ? barcodeCaptionSize(
        pattern.text,
        Math.max(MIN_CAPTION_PT, captionHeight * 2.4),
        element.frame.wMm,
        measurer,
      )
    : null;

  return [
    {
      kind: 'modules',
      elementId: element.id,
      frame: element.frame,
      rects,
      color: element.color,
      background: element.background,
      opacity,
      caption:
        captionPt !== null
          ? {
              text: pattern.text,
              yMm: element.frame.yMm + barHeight,
              sizePt: captionPt,
              fontToken: 'inter',
            }
          : undefined,
      ...(element.showText && captionPt === null ? { captionHidden: true as const } : {}),
    },
  ];
}

export function resolveQrElement(
  element: QrElement,
  product: Product | null,
  preview: boolean,
): ResolvedPrimitive[] {
  const raw = codeSourceValue(element.source, element.literal, product);
  const value = raw || (preview ? 'https://linearbits.com' : '');
  const base: ResolvedModulesPrimitive = {
    kind: 'modules',
    elementId: element.id,
    frame: element.frame,
    rects: [],
    color: element.color,
    background: element.background,
    opacity: element.opacity ?? 1,
  };
  if (!value) return [{ ...base, error: 'No QR value' }];

  const { matrix, error } = encodeQr(value, element.ecLevel);
  if (!matrix) return [{ ...base, error: error ?? 'Invalid QR value' }];

  const rects = qrModuleRects(matrix, element.frame.wMm, element.frame.hMm, element.margin).map(
    (rect) => ({
      xMm: element.frame.xMm + rect.xMm,
      yMm: element.frame.yMm + rect.yMm,
      wMm: rect.wMm,
      hMm: rect.hMm,
    }),
  );

  return [{ ...base, rects }];
}
