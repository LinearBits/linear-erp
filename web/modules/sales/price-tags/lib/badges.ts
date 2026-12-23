import type {
  Frame,
  LabelData,
  LabelElement,
  Mm,
  ShapeElement,
  TextElement,
  TextStyle,
} from '../types';
import {
  AR_LINE_HEIGHT,
  CAIRO_INK_DESCENT_EM,
  arabicDescenderReserve,
  inkUnder,
  placeBlock,
  previewCard,
  scriptRows,
  sideShare,
  type BlockContext,
  type Script,
} from './adBlocks';
import {
  BADGES,
  BADGE_GROUPS,
  BADGE_LANGUAGES,
  BADGE_MIME,
  GOLD,
  INK,
  badgeDragPayload,
  getBadge,
  isBadgeLanguage,
  parseBadgeDrag,
  type BadgeDefinition,
  type BadgeId,
  type BadgeLanguage,
  type BadgeShape,
} from './badgeCatalog';
import { customBrandPalette, inkOn, type BrandPalette } from './brandKit';
import { DEFAULT_TEXT_STYLE, makeId } from './elementFactory';
import type { PathVertex } from './shapePath';
import { PT_TO_MM } from './units';

export {
  CAIRO_INK_DESCENT_EM,
  BADGES,
  BADGE_GROUPS,
  BADGE_LANGUAGES,
  BADGE_MIME,
  badgeDragPayload,
  getBadge,
  isBadgeLanguage,
  parseBadgeDrag,
};
export type { BadgeDefinition, BadgeId, BadgeLanguage };

/* ------------------------------------------------------------ geometry */

const CRESCENT_OFFSET = 0.42;
const CRESCENT_INNER_RADIUS = 0.86;
const CRESCENT_SEGMENTS = 28;

/**
 * A simple polygon: the outer circle's arc around the left, then the inner
 * circle's arc back, both inside one disc, so even-odd fills show no hole.
 * Normalised to its own bounding box; the opening faces right.
 */
function crescentOutline(): { vertices: PathVertex[]; aspect: number } {
  const d = CRESCENT_OFFSET;
  const r = CRESCENT_INNER_RADIUS;
  const meetX = (1 - r * r + d * d) / (2 * d);
  const meetY = Math.sqrt(1 - meetX * meetX);
  const outerStart = Math.atan2(-meetY, meetX);
  const outerSweep = Math.PI * 2 - 2 * Math.abs(outerStart);
  const innerStart = Math.atan2(meetY, meetX - d);
  const innerSweep = Math.PI * 2 - 2 * innerStart;
  const raw: PathVertex[] = [];
  for (let i = 0; i <= CRESCENT_SEGMENTS; i += 1) {
    const angle = outerStart - (outerSweep * i) / CRESCENT_SEGMENTS;
    raw.push({ x: Math.cos(angle), y: Math.sin(angle) });
  }
  for (let i = 1; i < CRESCENT_SEGMENTS; i += 1) {
    const angle = innerStart + (innerSweep * i) / CRESCENT_SEGMENTS;
    raw.push({ x: d + r * Math.cos(angle), y: r * Math.sin(angle) });
  }
  const xs = raw.map((point) => point.x);
  const ys = raw.map((point) => point.y);
  const minX = Math.min(...xs);
  const minY = Math.min(...ys);
  const width = Math.max(...xs) - minX;
  const height = Math.max(...ys) - minY;
  const unit = (value: number) => Math.min(1, Math.max(0, Math.round(value * 10_000) / 10_000));
  return {
    vertices: raw.map((point) => ({
      x: unit((point.x - minX) / width),
      y: unit((point.y - minY) / height),
    })),
    aspect: width / height,
  };
}

const CRESCENT = crescentOutline();

export const CRESCENT_VERTICES: readonly PathVertex[] = CRESCENT.vertices;

/** Width over height, so the crescent's frame never stretches it. */
export const CRESCENT_ASPECT = CRESCENT.aspect;

function mirrored(vertices: readonly PathVertex[]): PathVertex[] {
  return vertices.map((vertex) => ({ x: 1 - vertex.x, y: vertex.y }));
}

function fitBox(maxW: Mm, maxH: Mm, aspect: number): { w: Mm; h: Mm } {
  const w = Math.max(0, Math.min(maxW, maxH * aspect));
  return { w, h: w / aspect };
}

function inset(frame: Frame, wFraction: number, hFraction: number): Frame {
  const wMm = frame.wMm * wFraction;
  const hMm = frame.hMm * hFraction;
  return {
    xMm: frame.xMm + (frame.wMm - wMm) / 2,
    yMm: frame.yMm + (frame.hMm - hMm) / 2,
    wMm,
    hMm,
  };
}

function padded(frame: Frame, padX: Mm, padY: Mm): Frame {
  return {
    xMm: frame.xMm + padX,
    yMm: frame.yMm + padY,
    wMm: Math.max(0, frame.wMm - padX * 2),
    hMm: Math.max(0, frame.hMm - padY * 2),
  };
}

/* ------------------------------------------------------------ paint */

export interface BadgePaint {
  fill: string;
  ornament: string;
  ink: string;
}

export function badgePaint(badge: BadgeDefinition, brandColors?: BrandPalette): BadgePaint {
  const brand = customBrandPalette(brandColors);
  if (badge.id === 'name-lockup') {
    return {
      fill: brand?.secondary ?? badge.color,
      ornament: brand?.accent ?? badge.ornament ?? GOLD,
      ink: brand?.secondary ?? badge.ink ?? INK,
    };
  }
  if (brand) {
    const fill = badge.tone === 'offer' ? brand.accent : brand.primary;
    const ornament = badge.tone === 'offer' ? brand.primary : brand.accent;
    return {
      fill,
      ornament,
      ink: inkOn(fill, ['#ffffff', brand.secondary, INK]),
    };
  }
  return {
    fill: badge.color,
    ornament: badge.ornament ?? GOLD,
    ink: inkOn(badge.color, [...(badge.ink ? [badge.ink] : []), '#ffffff', INK]),
  };
}

/* ------------------------------------------------------------ elements */

function shapeElement(
  name: string,
  frame: Frame,
  fill: string,
  options: Partial<ShapeElement> = {},
): ShapeElement {
  return {
    id: makeId('shape'),
    type: 'shape',
    name,
    frame,
    shape: 'rect',
    fill,
    ...options,
  };
}

function scriptStyle(
  script: Script,
  frame: Frame,
  color: string,
  extra: Partial<TextStyle> = {},
): TextStyle {
  const lineHeight = script === 'ar' ? AR_LINE_HEIGHT : 1;
  const sizePt = Math.max(4, Math.min(160, frame.hMm / PT_TO_MM / lineHeight));
  const base: TextStyle = {
    ...DEFAULT_TEXT_STYLE,
    sizePt,
    weight: 700,
    color,
    align: 'center',
    valign: 'middle',
    lineHeight,
    autoFit: true,
  };
  return script === 'ar'
    ? { ...base, fontToken: 'cairo', rtl: true, letterSpacing: 0, ...extra }
    : {
        ...base,
        fontToken: 'archivo',
        uppercase: true,
        letterSpacing: 30,
        ...extra,
      };
}

function textElement(name: string, frame: Frame, content: string, style: TextStyle): TextElement {
  return {
    id: makeId('text'),
    type: 'text',
    name,
    frame,
    content,
    style,
  };
}

function wordingTexts(
  badge: BadgeDefinition,
  area: Frame,
  language: BadgeLanguage,
  ink: string,
  label: string,
): TextElement[] {
  return scriptRows(area, language).map(({ script, frame }) =>
    textElement(
      script === 'ar' ? `${label} text (Arabic)` : `${label} text`,
      frame,
      script === 'ar' ? badge.ar : badge.en,
      scriptStyle(script, frame, ink),
    ),
  );
}

interface ClaimLayout {
  aspect: number;
  /** Text area inside the outer frame. */
  area(outer: Frame): Frame;
  options(outer: Frame): Partial<ShapeElement>;
}

function claimLayout(shape: BadgeShape, bilingual: boolean): ClaimLayout {
  switch (shape) {
    case 'circle':
      return {
        aspect: 1,
        area: (outer) => (bilingual ? inset(outer, 0.7, 0.66) : inset(outer, 0.78, 0.56)),
        options: () => ({ shape: 'ellipse' }),
      };
    case 'burst':
      return {
        aspect: 1,
        area: (outer) => (bilingual ? inset(outer, 0.44, 0.43) : inset(outer, 0.54, 0.3)),
        options: () => ({ shape: 'starburst', points: 16 }),
      };
    case 'ribbon':
      return {
        aspect: bilingual ? 2.8 : 3.6,
        area: (outer) => {
          const notch = Math.min(outer.wMm * 0.12, outer.hMm / 2);
          const padY = outer.hMm * (bilingual ? 0.1 : 0.14);
          return padded(outer, notch + outer.hMm * 0.12, padY);
        },
        options: () => ({ shape: 'ribbon' }),
      };
    case 'tag':
      return {
        aspect: bilingual ? 2.4 : 3,
        area: (outer) =>
          padded(
            outer,
            outer.hMm * (bilingual ? 0.16 : 0.22),
            outer.hMm * (bilingual ? 0.1 : 0.14),
          ),
        options: (outer) => ({ radiusMm: outer.hMm * 0.14 }),
      };
    case 'pill':
    default:
      return {
        aspect: bilingual ? 2.6 : 3.2,
        area: (outer) =>
          padded(outer, outer.hMm * (bilingual ? 0.24 : 0.4), outer.hMm * (bilingual ? 0.1 : 0.14)),
        options: (outer) => ({
          radiusMm: bilingual ? outer.hMm * 0.3 : outer.hMm / 2,
        }),
      };
  }
}

export interface BadgeContext extends BlockContext {
  language: BadgeLanguage;
  /** Project brand kit; only a customised kit recolours the badge. */
  brandColors?: BrandPalette | undefined;
}

function buildClaim(
  badge: BadgeDefinition,
  context: BadgeContext,
  paint: BadgePaint,
): LabelElement[] {
  const layout = claimLayout(badge.shape ?? 'pill', context.language === 'bilingual');
  const size = fitBox(
    sideShare(context.widthMm, 0.32, 22, 0.6),
    sideShare(context.heightMm, 0.4, 12, 0.6),
    layout.aspect,
  );
  const outer = placeBlock(context, size.w, size.h);
  const label = `${badge.name} ${badge.tone === 'offer' ? 'badge' : 'claim badge'}`;
  return [
    shapeElement(label, outer, paint.fill, layout.options(outer)),
    ...wordingTexts(badge, layout.area(outer), context.language, paint.ink, label),
  ];
}

function buildRamadanRibbon(
  badge: BadgeDefinition,
  context: BadgeContext,
  paint: BadgePaint,
): LabelElement[] {
  const bilingual = context.language === 'bilingual';
  const size = fitBox(
    sideShare(context.widthMm, 0.7, 34, 0.9),
    sideShare(context.heightMm, 0.3, 12, 0.5),
    bilingual ? 3.1 : 4,
  );
  const outer = placeBlock(context, size.w, size.h);
  const rtl = context.language !== 'en';
  const notch = Math.min(outer.wMm * 0.12, outer.hMm / 2);
  const margin = notch + outer.hMm * 0.1;
  const crescentH = outer.hMm * 0.64;
  const crescentW = crescentH * CRESCENT_ASPECT;
  const crescentX = rtl ? outer.xMm + outer.wMm - margin - crescentW : outer.xMm + margin;
  const crescent: Frame = {
    xMm: crescentX,
    yMm: outer.yMm + (outer.hMm - crescentH) / 2,
    wMm: crescentW,
    hMm: crescentH,
  };
  const starSize = crescentH * 0.28;
  const starCenterX = rtl ? 1 - 0.72 : 0.72;
  const star: Frame = {
    xMm: crescent.xMm + crescent.wMm * starCenterX - starSize / 2,
    yMm: crescent.yMm + crescent.hMm * 0.36 - starSize / 2,
    wMm: starSize,
    hMm: starSize,
  };
  const gap = outer.hMm * 0.1;
  const textLeft = rtl ? outer.xMm + margin : crescent.xMm + crescent.wMm + gap;
  const textRight = rtl ? crescent.xMm - gap : outer.xMm + outer.wMm - margin;
  const area: Frame = {
    xMm: textLeft,
    yMm: outer.yMm + outer.hMm * 0.12,
    wMm: Math.max(0, textRight - textLeft),
    hMm: outer.hMm * 0.76,
  };
  return [
    shapeElement('Ramadan ribbon', outer, paint.fill, { shape: 'ribbon' }),
    shapeElement('Ramadan crescent', crescent, paint.ornament, {
      shape: 'path',
      vertices: rtl ? mirrored(CRESCENT_VERTICES) : [...CRESCENT_VERTICES],
    }),
    shapeElement('Ramadan crescent star', star, paint.ornament, {
      shape: 'starburst',
      points: 5,
    }),
    ...wordingTexts(badge, area, context.language, paint.ink, 'Ramadan ribbon'),
  ];
}

function buildEidBadge(
  badge: BadgeDefinition,
  context: BadgeContext,
  paint: BadgePaint,
): LabelElement[] {
  const size = fitBox(
    sideShare(context.widthMm, 0.4, 22, 0.6),
    sideShare(context.heightMm, 0.72, 22, 0.9),
    1,
  );
  const outer = placeBlock(context, size.w, size.h);
  const seal = inset(outer, 0.74, 0.74);
  const area = context.language === 'bilingual' ? inset(seal, 0.74, 0.62) : inset(seal, 0.8, 0.52);
  return [
    shapeElement('Eid burst', outer, paint.ornament, {
      shape: 'starburst',
      points: 18,
    }),
    shapeElement('Eid seal', seal, paint.fill, { shape: 'ellipse' }),
    ...wordingTexts(badge, area, context.language, paint.ink, 'Eid Mubarak'),
  ];
}

function buildNameLockup(
  badge: BadgeDefinition,
  context: BadgeContext,
  paint: BadgePaint,
): LabelElement[] {
  const size = fitBox(context.widthMm * 0.7, context.heightMm * 0.34, 3.2);
  // The names sit straight on the design, so they take an ink that reads there.
  const outer = placeBlock(context, size.w, size.h, 0, 0, {
    ink: paint.ink,
    floor: 3,
  });
  const ink = inkUnder(outer, context, paint.ink);
  const arFrame: Frame = { ...outer, hMm: outer.hMm * 0.46 };
  const ruleH = Math.max(0.3, outer.hMm * 0.04);
  const rule: Frame = {
    xMm: outer.xMm + outer.wMm * 0.39,
    yMm: arFrame.yMm + arFrame.hMm + arabicDescenderReserve(arFrame.hMm) + outer.hMm * 0.02,
    wMm: outer.wMm * 0.22,
    hMm: ruleH,
  };
  const enTop = rule.yMm + ruleH + outer.hMm * 0.04;
  const enFrame: Frame = {
    ...outer,
    yMm: enTop,
    hMm: outer.yMm + outer.hMm - enTop,
  };
  return [
    textElement('Arabic name', arFrame, badge.ar, scriptStyle('ar', arFrame, ink)),
    shapeElement('Name lockup rule', rule, paint.ornament, { radiusMm: 99 }),
    textElement(
      'English name',
      enFrame,
      badge.en,
      scriptStyle('en', enFrame, ink, {
        fontToken: 'inter',
        uppercase: false,
        letterSpacing: 10,
        lineHeight: 1.1,
      }),
    ),
  ];
}

export function buildBadge(id: BadgeId, context: BadgeContext): LabelElement[] {
  const badge = getBadge(id);
  const paint = badgePaint(badge, context.brandColors);
  const resolved: BadgeContext = badge.bilingualOnly
    ? { ...context, language: 'bilingual' }
    : context;
  switch (badge.id) {
    case 'ramadan-ribbon':
      return buildRamadanRibbon(badge, resolved, paint);
    case 'eid-badge':
      return buildEidBadge(badge, resolved, paint);
    case 'name-lockup':
      return buildNameLockup(badge, resolved, paint);
    default:
      return buildClaim(badge, resolved, paint);
  }
}

const PREVIEW_ARTBOARD_MM = 100;

/**
 * The badge alone on a white card cropped to its artwork, for the panel's
 * thumbnails, which resolve and draw it like any design.
 */
export function badgePreviewData(
  id: BadgeId,
  language: BadgeLanguage,
  brandColors?: BrandPalette,
): LabelData {
  return previewCard(
    getBadge(id).name,
    buildBadge(id, {
      widthMm: PREVIEW_ARTBOARD_MM,
      heightMm: PREVIEW_ARTBOARD_MM,
      language,
      brandColors,
    }),
  );
}
