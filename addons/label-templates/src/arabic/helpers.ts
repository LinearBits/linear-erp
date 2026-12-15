import type { Frame, PriceStyle, ShapeElement } from '../model.js';
import type { TemplateDefaults, TemplateSizeContext, TemplateTheme } from '../types.js';
import {
  makePt,
  photoFactory,
  priceFactory,
  rel,
  ruleFactory,
  shape,
  textFactory,
} from '../elements.js';

export const pt = makePt(7);

export const RTL = {
  fontToken: 'cairo',
  align: 'right',
  rtl: true,
  autoFit: true,
} as const;

export const text = textFactory({ pt, style: RTL });

export const price = priceFactory({
  pt,
  ratio: 0.76,
  style: { ...RTL, arabicNumerals: true, currencyPosition: 'after' },
});

export const photo = photoFactory({
  fit: 'contain',
  radiusMm: 4,
  name: 'صورة المنتج',
});

export const line = ruleFactory(0.45);

export const arabicWasStyle = (
  t: TemplateTheme,
  extra: Partial<PriceStyle> = {},
): Partial<PriceStyle> => ({
  color: t.muted,
  strikethrough: true,
  weight: 400,
  ...extra,
});

export const defaults = (
  locale: string,
  currency: TemplateDefaults['currency'],
  product: TemplateDefaults['product'],
): TemplateDefaults => ({ locale, currency, product });

export const THURSDAY_GOLD = '#f9c835';

export const onPoster = (
  size: TemplateSizeContext,
  x: number,
  y: number,
  width: number,
  height: number,
  rotationDeg?: number,
): Frame => ({
  ...rel(size, x / 1200, y / 1600, width / 1200, height / 1600),
  ...(rotationDeg ? { rotationDeg } : {}),
});

export const splash = (
  size: TemplateSizeContext,
  id: string,
  cx: number,
  cy: number,
  side: 'left' | 'right',
  length = 58,
): ShapeElement[] => {
  const px = Math.min(size.widthMm / 1200, size.heightMm / 1600);
  const thickness = length * 0.27;
  const turn = side === 'left' ? 1 : -1;
  const reach = side === 'left' ? -1 : 1;
  return [
    { dx: 0, dy: -length * 0.66, angle: 35 * turn },
    { dx: reach * length * 0.22, dy: 0, angle: 0 },
    { dx: 0, dy: length * 0.66, angle: -35 * turn },
  ].map((dash, index) =>
    shape(
      `${id}-${index + 1}`,
      onPoster(
        size,
        cx + dash.dx - length / 2,
        cy + dash.dy - thickness / 2,
        length,
        thickness,
        dash.angle,
      ),
      THURSDAY_GOLD,
      'rect',
      { radiusMm: (thickness * px) / 2 },
    ),
  );
};
