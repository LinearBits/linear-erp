import type { Frame, Gradient, ShapeElement } from '../model.js';
import type { LabelTemplate } from '../types.js';
import {
  artboard,
  backdrop,
  gradient,
  hexMix,
  latinText,
  palette,
  shape,
  theme,
  type Artboard,
  type Box,
} from './kit.js';

const REF_W = 1600;
const REF_H = 533.33;
const BAND: Box = [0, 90, 1600, 330];
const BAND_TOP = BAND[1];
const BAND_BOTTOM = BAND[1] + BAND[3];

const HEADLINE: Box = [60, 111, 1480, 290];
const HEADLINE_PX = 272;
const HEADLINE_TRACKING = -20;
/** Advance of the widest line when "SALE 50%" stacks, in ems at that tracking. */
const STACKED_LINE_EM = 2.81;
/** Ref px the band's shadow fades over. */
const CAST_PX = 22;

const CRIMSON_BAND = theme('crimson-band', 'Crimson band', {
  accent: '#c00036',
  accentInk: '#ffffff',
  ink: '#ffffff',
  muted: '#b30033',
  paper: '#ffffff',
});
const SOLID_RED = theme('solid-red', 'Solid red', {
  accent: '#e60000',
  accentInk: '#ffffff',
  ink: '#ffffff',
  muted: '#d60000',
  paper: '#e60000',
});
const MIDNIGHT_BAND = theme('midnight-band', 'Midnight band', {
  accent: '#111111',
  accentInk: '#ffd60a',
  ink: '#ffd60a',
  muted: '#111111',
  paper: '#ffffff',
});

const RED_FROM = '#f00a0a';
const RED_TO = '#d60000';

interface EdgeLine {
  color: string;
  opacity: number;
  /** Thickness in ref px. */
  px: number;
  /**
   * Ref px of the line that sits outside the band. An opaque keyline
   * straddles the edge so pixel snapping on small previews never lets a
   * sliver of the band show past it.
   */
  outside: number;
}

interface BandColours {
  background: string | Gradient;
  band: Gradient;
  text: string;
  /** Hard depth under the lettering. */
  depth: string;
  /** Peak opacity of the white corner gloss; omitted with the edges when 0. */
  gloss: number;
  /** The lit line along the band's top edge. */
  highlight: EdgeLine;
  /** The line along the band's bottom edge. */
  shade: EdgeLine;
  /**
   * Tint and peak opacity of the soft shadow the band casts, dark so it shades
   * any paper; none when the band is flush.
   */
  cast?: { color: string; opacity: number } | undefined;
  /**
   * Opaque colour behind the band, out to the edge lines' outer edges. The
   * band then stops at the lines' inner edges, so a scaled gallery card never
   * shows the band through a keyline's antialiased outer row.
   */
  rim?: string | undefined;
}

const colours = palette<BandColours>({
  [CRIMSON_BAND.id]: {
    background: '#ffffff',
    band: gradient('#c8003b', '#b30033'),
    text: '#ffffff',
    depth: '#8a0028',
    gloss: 0.18,
    highlight: { color: '#ffffff', opacity: 0.12, px: 6, outside: 0 },
    shade: { color: '#000000', opacity: 0.1, px: 6, outside: 0 },
    cast: { color: '#62001e', opacity: 0.133 },
  },
  [SOLID_RED.id]: {
    background: gradient(RED_FROM, RED_TO),
    // The band takes the backdrop's own colours where it sits, so it melts away.
    band: gradient(
      hexMix(RED_FROM, RED_TO, BAND_TOP / REF_H),
      hexMix(RED_FROM, RED_TO, BAND_BOTTOM / REF_H),
    ),
    text: '#ffffff',
    depth: '#a80000',
    gloss: 0,
    highlight: { color: '#ffffff', opacity: 0, px: 6, outside: 0 },
    shade: { color: '#000000', opacity: 0, px: 6, outside: 0 },
  },
  [MIDNIGHT_BAND.id]: {
    background: '#ffffff',
    band: gradient('#1b1b1b', '#0b0b0b'),
    text: '#ffd60a',
    depth: '#7f5f00',
    gloss: 0.12,
    highlight: { color: '#ffd60a', opacity: 1, px: 7, outside: 3 },
    shade: { color: '#ffd60a', opacity: 1, px: 7, outside: 3 },
    cast: { color: '#202020', opacity: 0.13 },
    rim: '#ffd60a',
  },
});

/**
 * A full-width strip hanging below a y on the artboard (or rising above it
 * when `up`), shifted `outsidePx` across it; its thickness follows the type
 * scale, so it stays a hairline on tall custom sizes.
 */
function strip(
  ab: Artboard,
  yRef: number,
  thicknessPx: number,
  { up = false, outsidePx = 0 } = {},
): Frame {
  const hMm = ab.mm(thicknessPx);
  const edgeMm = yRef * ab.sy;
  const shiftMm = ab.mm(outsidePx);
  return {
    xMm: 0,
    yMm: up ? edgeMm - hMm + shiftMm : edgeMm - shiftMm,
    wMm: ab.size.widthMm,
    hMm,
  };
}

/** A soft light hugging one top corner of the band: feathered ellipses. */
function cornerGloss(ab: Artboard, side: 'left' | 'right', peak: number): ShapeElement[] {
  const id = `gloss-${side}`;
  const name = side === 'left' ? 'Left gloss' : 'Right gloss';
  const steps = 5;
  const centreMm = BAND_TOP * ab.sy + ab.mm(10);
  return Array.from({ length: steps }, (_, i) => {
    const insetX = (i * 90) / steps;
    const w = ab.mm(220 - insetX * 2);
    const h = ab.mm(40 - (i * 28) / steps);
    const x = side === 'left' ? ab.mm(insetX) : ab.size.widthMm - ab.mm(insetX) - w;
    return shape(
      ab,
      `${id}-${i + 1}`,
      'ellipse',
      { xMm: x, yMm: centreMm - h / 2, wMm: w, hMm: h },
      { fill: '#ffffff', opacity: peak / steps, name: `${name} ${i + 1}` },
    );
  });
}

/**
 * The soft shadow under the band: full-width strips of one dark tint stacked
 * below it, each fainter than the one above. A strip takes the opacity that a
 * linear fade from `opacity` to nothing has at its middle; the fade's last
 * half strip is bare paper.
 */
function castShadow(ab: Artboard, cast: { color: string; opacity: number }): ShapeElement[] {
  const steps = 6;
  const topMm = BAND_BOTTOM * ab.sy;
  const stripMm = ab.mm(CAST_PX / (steps + 0.5));
  return Array.from({ length: steps }, (_, i) =>
    shape(
      ab,
      `cast-${i + 1}`,
      'rect',
      { xMm: 0, yMm: topMm + i * stripMm, wMm: ab.size.widthMm, hMm: stripMm },
      {
        fill: cast.color,
        opacity: (cast.opacity * (steps - i)) / (steps + 0.5),
        name: `Band shadow ${i + 1}`,
      },
    ),
  );
}

/**
 * The headline's starting size. On the banner it is one line; where the
 * label is taller than the banner, start big enough for "SALE" over "50%" to
 * fill the band and let autoFit settle it.
 */
function headlinePx(ab: Artboard): number {
  const frameWMm = HEADLINE[2] * ab.sx;
  const frameHMm = HEADLINE[3] * ab.sy;
  const stackedMm = Math.min(frameHMm / 2, frameWMm / STACKED_LINE_EM) * 0.98;
  return Math.max(HEADLINE_PX, stackedMm / ab.px);
}

export const SALE_BAND_BANNER: LabelTemplate = {
  id: 'sale-band-banner',
  name: 'Sale Band',
  category: 'sale',
  description:
    'A heavy white SALE 50% on a glossy crimson band that runs edge to edge across a web banner.',
  bestFor: 'Website hero banners and marketplace sale slots',
  tags: ['sale', 'banner', 'web banner', 'percent', 'social', 'تخفيضات'],
  defaultSizeId: 'banner-3x1',
  suitedSizes: ['social', 'custom'],
  themes: [CRIMSON_BAND, SOLID_RED, MIDNIGHT_BAND],
  build(size, t) {
    const ab = artboard(size, REF_W, REF_H);
    const p = colours(t);
    const cast = p.cast ? castShadow(ab, p.cast) : [];
    const gloss =
      p.gloss > 0
        ? [
            ...cornerGloss(ab, 'left', p.gloss),
            ...cornerGloss(ab, 'right', p.gloss),
            shape(
              ab,
              'highlight',
              'rect',
              strip(ab, BAND_TOP, p.highlight.px, {
                outsidePx: p.highlight.outside,
              }),
              {
                fill: p.highlight.color,
                opacity: p.highlight.opacity,
                name: 'Band top edge',
              },
            ),
            shape(
              ab,
              'shade',
              'rect',
              strip(ab, BAND_BOTTOM, p.shade.px, {
                up: true,
                outsidePx: p.shade.outside,
              }),
              {
                fill: p.shade.color,
                opacity: p.shade.opacity,
                name: 'Band bottom edge',
              },
            ),
          ]
        : [];
    const topMm = BAND_TOP * ab.sy;
    const bottomMm = BAND_BOTTOM * ab.sy;
    const rim = p.rim
      ? [
          shape(
            ab,
            'rim',
            'rect',
            {
              xMm: 0,
              yMm: topMm - ab.mm(p.highlight.outside),
              wMm: ab.size.widthMm,
              hMm: bottomMm - topMm + ab.mm(p.highlight.outside + p.shade.outside),
            },
            { fill: p.rim, name: 'Band rim' },
          ),
        ]
      : [];
    const insetTop = ab.mm(p.highlight.px - p.highlight.outside);
    const insetBottom = ab.mm(p.shade.px - p.shade.outside);
    const band: Frame | Box = p.rim
      ? {
          xMm: 0,
          yMm: topMm + insetTop,
          wMm: ab.size.widthMm,
          hMm: bottomMm - topMm - insetTop - insetBottom,
        }
      : BAND;
    return {
      background: backdrop(p.background),
      elements: [
        ...cast,
        ...rim,
        shape(ab, 'band', 'rect', band, { gradient: p.band, name: 'Band' }),
        ...gloss,
        latinText(ab, 'headline', HEADLINE, 'SALE 50%', {
          font: 'archivo',
          fontPx: headlinePx(ab),
          letterSpacing: HEADLINE_TRACKING,
          color: p.text,
          shadow: { dy: 6, color: p.depth },
          name: 'Headline',
        }),
      ],
    };
  },
};
