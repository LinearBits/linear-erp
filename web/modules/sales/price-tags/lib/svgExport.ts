import type {
  DropShadow,
  Frame,
  Gradient,
  ImageAdjust,
  Mm,
  ResolvedImagePrimitive,
  ResolvedLabel,
  ResolvedModulesPrimitive,
  ResolvedPrimitive,
  ResolvedTextPrimitive,
  Stroke,
  TextRun,
} from '../types';
import { containsArabic, getFont } from './fonts';
import { gradientVector } from './gradient';
import { cssFilterFor, isNeutralAdjust, svgFilterFor } from './imageAdjust';
import { runGroups } from './runOrder';
import {
  baselineInLineBox,
  CAPTION_LINE_HEIGHT,
  CAPTION_TRACKING_EM,
  DECORATION_THICKNESS_EM,
  textBaselines,
} from './textLayout';
import { ptToMm } from './units';

export interface LabelSvgOptions {
  fontCss?: string | undefined;
  background?: boolean | undefined;
}

function fmt(value: number): string {
  const rounded = Math.round(value * 1000) / 1000;
  return Object.is(rounded, -0) ? '0' : String(rounded);
}

/** Characters XML 1.0 forbids: one of them fails the whole document. */
const XML_FORBIDDEN =
  // eslint-disable-next-line no-control-regex -- XML 1.0 forbids these characters; finding them is the point.
  /[\u0000-\u0008\u000b\u000c\u000e-\u001f\ufffe\uffff]|[\ud800-\udbff](?![\udc00-\udfff])|(?<![\ud800-\udbff])[\udc00-\udfff]/g;

function esc(text: string): string {
  return text
    .replace(XML_FORBIDDEN, '')
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&apos;');
}

function dashArray(dash: Stroke['dash']): string | null {
  if (dash === 'dashed') return '1.5 1';
  if (dash === 'dotted') return '0.4 0.8';
  return null;
}

function strokeAttrs(stroke: Stroke | undefined): string {
  if (!stroke) return '';
  const dash = dashArray(stroke.dash);
  return (
    ` stroke="${esc(stroke.color)}" stroke-width="${fmt(Math.max(0.05, stroke.widthMm))}"` +
    (dash ? ` stroke-dasharray="${dash}"` : '')
  );
}

function safeId(elementId: string): string {
  return elementId.replace(/[^a-zA-Z0-9_-]/g, '-');
}

function defsWrap(parts: string[]): string {
  return parts.length > 0 ? `<defs>${parts.join('')}</defs>` : '';
}

/** CSS blur radius is twice the Gaussian deviation the filter primitive takes. */
function shadowSigma(shadow: DropShadow): Mm {
  return Math.max(0, shadow.blurMm) / 2;
}

function shadowRegion(shadow: DropShadow, frame: Frame): Frame {
  const sigma = shadowSigma(shadow);
  // A Gaussian is spent by 3 sigma; the old -50%/200% box stays as a floor so
  // ink that spills past the frame (an overflowing glyph) is never cut.
  const padX = Math.max(Math.abs(shadow.dxMm) + sigma * 3, frame.wMm / 2);
  const padY = Math.max(Math.abs(shadow.dyMm) + sigma * 3, frame.hMm / 2);
  return {
    xMm: frame.xMm - padX,
    yMm: frame.yMm - padY,
    wMm: frame.wMm + padX * 2,
    hMm: frame.hMm + padY * 2,
  };
}

function filterOpen(id: string, region: Frame): string {
  return (
    `<filter id="${id}" filterUnits="userSpaceOnUse"` +
    ` x="${fmt(region.xMm)}" y="${fmt(region.yMm)}"` +
    ` width="${fmt(region.wMm)}" height="${fmt(region.hMm)}"` +
    ' color-interpolation-filters="sRGB">'
  );
}

function dropShadowFilterSvg(id: string, shadow: DropShadow, frame: Frame): string {
  return (
    filterOpen(id, shadowRegion(shadow, frame)) +
    `<feDropShadow dx="${fmt(shadow.dxMm)}" dy="${fmt(shadow.dyMm)}"` +
    ` stdDeviation="${fmt(shadowSigma(shadow))}"` +
    ` flood-color="${esc(shadow.color)}"/></filter>`
  );
}

function linearGradientSvg(id: string, gradient: Gradient, frame: Frame): string {
  const axis = gradientVector(gradient, frame);
  return (
    `<linearGradient id="${id}" gradientUnits="userSpaceOnUse"` +
    ` x1="${fmt(axis.x1)}" y1="${fmt(axis.y1)}" x2="${fmt(axis.x2)}" y2="${fmt(axis.y2)}">` +
    `<stop offset="0" stop-color="${esc(gradient.from)}"/>` +
    `<stop offset="1" stop-color="${esc(gradient.to)}"/></linearGradient>`
  );
}

interface ShapePaint {
  defs: string;
  fill: string | undefined;
  filterAttr: string;
}

function shapePaint(
  elementId: string,
  frame: Frame,
  fill: string | undefined,
  gradient: Gradient | undefined,
  shadow: DropShadow | undefined,
): ShapePaint {
  const id = safeId(elementId);
  const defs: string[] = [];
  let resolvedFill = fill;
  if (gradient) {
    const gradientId = `shape-gradient-${id}`;
    defs.push(linearGradientSvg(gradientId, gradient, frame));
    resolvedFill = `url(#${gradientId})`;
  }
  let filterAttr = '';
  if (shadow) {
    const shadowId = `shape-shadow-${id}`;
    defs.push(dropShadowFilterSvg(shadowId, shadow, frame));
    filterAttr = ` filter="url(#${shadowId})"`;
  }
  return { defs: defsWrap(defs), fill: resolvedFill, filterAttr };
}

function groupWrap(content: string, frame: Frame | null, opacity: number): string {
  const transforms: string[] = [];
  if (frame?.rotationDeg) {
    const cx = frame.xMm + frame.wMm / 2;
    const cy = frame.yMm + frame.hMm / 2;
    transforms.push(`rotate(${fmt(frame.rotationDeg)} ${fmt(cx)} ${fmt(cy)})`);
  }
  const needsGroup = transforms.length > 0 || opacity < 1;
  if (!needsGroup) return content;
  const attrs =
    (transforms.length > 0 ? ` transform="${transforms.join(' ')}"` : '') +
    (opacity < 1 ? ` opacity="${fmt(opacity)}"` : '');
  return `<g${attrs}>${content}</g>`;
}

function roundedRectSvg(
  x: Mm,
  y: Mm,
  w: Mm,
  h: Mm,
  radiusMm: Mm,
  fill: string | undefined,
  extraAttrs = '',
): string {
  const radius = Math.max(0, Math.min(radiusMm, Math.min(w, h) / 2));
  const rx = radius > 0.01 ? ` rx="${fmt(radius)}"` : '';
  const fillAttr = ` fill="${fill ? esc(fill) : 'none'}"`;
  return `<rect x="${fmt(x)}" y="${fmt(y)}" width="${fmt(w)}" height="${fmt(h)}"${rx}${fillAttr}${extraAttrs}/>`;
}

function textSvg(p: ResolvedTextPrimitive): string {
  const font = getFont(p.fontToken);
  const padding = p.background?.paddingMm ?? 0;
  const innerX = p.frame.xMm + padding;
  const innerY = p.frame.yMm + padding;
  const innerW = Math.max(0.1, p.frame.wMm - padding * 2);
  const innerH = Math.max(0.1, p.frame.hMm - padding * 2);

  const emMm = ptToMm(p.sizePt);
  const baselines = textBaselines(p, innerY, innerH);

  const anchorX =
    p.align === 'center' ? innerX + innerW / 2 : p.align === 'left' ? innerX : innerX + innerW;

  const parts: string[] = [];
  const arabic = p.lines.some((line) => line.runs.some((run) => containsArabic(run.text)));
  if (p.background) {
    parts.push(
      roundedRectSvg(
        p.frame.xMm,
        p.frame.yMm,
        p.frame.wMm,
        p.frame.hMm,
        p.background.radiusMm,
        p.background.fill,
      ),
    );
  }

  const baseAttrs =
    ` font-family="${esc(font.cssStack)}" font-weight="${p.weight}"` +
    (p.italic ? ' font-style="italic"' : '') +
    ` font-size="${fmt(emMm)}" fill="${esc(p.color)}"` +
    // No ligatures or contextual alternates for Latin text, as on the canvas.
    (arabic ? ' lang="ar" xml:lang="ar"' : ' style="font-variant-ligatures:none"') +
    (p.letterSpacing !== 0 ? ` letter-spacing="${fmt((emMm * p.letterSpacing) / 1000)}"` : '') +
    (p.stroke
      ? ` stroke="${esc(p.stroke.color)}" stroke-width="${fmt(p.stroke.widthMm)}"` +
        // Skia strokes the canvas's text with mitred joins cut off at 4.
        ' stroke-linejoin="miter" stroke-miterlimit="4" paint-order="stroke fill"'
      : '');

  const shadowId = `text-shadow-${safeId(p.elementId)}`;
  if (p.shadow) {
    parts.push(defsWrap([dropShadowFilterSvg(shadowId, p.shadow, p.frame)]));
  }

  // Chrome paints an SVG decoration with the fill and stroke of the element
  // that declares it and always skips descenders, where the canvas draws a
  // plain, unbroken bar in the text colour. The underline is that bar, under
  // the glyphs as CSS paints it; a strike is declared on a tspan without the
  // outline, whose glyphs take the outline back from a tspan inside it.
  const decorationMm = emMm * DECORATION_THICKNESS_EM;
  const glyphs: string[] = [];
  p.lines.forEach((line, index) => {
    const baselineY = baselines[index];
    if (p.underline && line.widthMm > 0) {
      const left =
        p.align === 'left'
          ? innerX
          : p.align === 'right'
            ? innerX + innerW - line.widthMm
            : innerX + (innerW - line.widthMm) / 2;
      glyphs.push(
        `<rect x="${fmt(left)}" y="${fmt(baselineY! + decorationMm / 2)}"` +
          ` width="${fmt(line.widthMm)}" height="${fmt(decorationMm)}" fill="${esc(p.color)}"/>`,
      );
    }
    let priorOffset = 0;
    const tspan = (run: TextRun, bidiAttrs: string): string => {
      const offset = -ptToMm(run.riseP);
      const dy = offset - priorOffset;
      priorOffset = offset;
      const attrs =
        (run.scale !== 1 ? ` font-size="${fmt(ptToMm(p.sizePt * run.scale))}"` : '') +
        (dy !== 0 ? ` dy="${fmt(dy)}"` : '') +
        bidiAttrs;
      if (!run.strikethrough) return `<tspan${attrs}>${esc(run.text)}</tspan>`;
      return p.stroke
        ? `<tspan${attrs} text-decoration="line-through" stroke="none">` +
            `<tspan stroke="${esc(p.stroke.color)}">${esc(run.text)}</tspan></tspan>`
        : `<tspan${attrs} text-decoration="line-through">${esc(run.text)}</tspan>`;
    };
    // Groups go out left to right in the order the canvas draws them, each a
    // bidi isolate shaped in its own direction. A text chunk reads "start" and
    // "end" in the direction of its first character, so an RTL first group
    // swaps them.
    const groups = runGroups(line.runs, p.rtl);
    if (p.rtl) groups.reverse();
    const firstRtl = groups[0]?.rtl ?? p.rtl;
    const anchor =
      p.align === 'center' ? 'middle' : (p.align === 'left') !== firstRtl ? 'start' : 'end';
    const tspans = groups
      .map((group) => {
        const bidi = ` direction="${group.rtl ? 'rtl' : 'ltr'}" unicode-bidi="isolate"`;
        return group.runs.length === 1
          ? tspan(group.runs[0]!, bidi)
          : `<tspan${bidi}>${group.runs.map((run) => tspan(run, '')).join('')}</tspan>`;
      })
      .join('');
    // The canvas draws runs with white-space: pre; default XML space handling
    // would strip a space leading the line, such as an RTL suffix's.
    glyphs.push(
      `<text x="${fmt(anchorX)}" y="${fmt(baselineY!)}"${baseAttrs}` +
        ` text-anchor="${anchor}" xml:space="preserve" direction="ltr" unicode-bidi="isolate">${tspans}</text>`,
    );
  });

  parts.push(p.shadow ? `<g filter="url(#${shadowId})">${glyphs.join('')}</g>` : glyphs.join(''));

  return groupWrap(parts.join(''), p.frame, p.opacity);
}

function modulesSvg(p: ResolvedModulesPrimitive): string {
  if (p.error) return '';
  const parts: string[] = [];
  if (p.background) {
    parts.push(roundedRectSvg(p.frame.xMm, p.frame.yMm, p.frame.wMm, p.frame.hMm, 0, p.background));
  }
  if (p.rects.length > 0) {
    // One path for every bar and module: separate rects are anti-aliased one
    // by one, so an edge they share on a fractional pixel shows a light seam.
    const d = p.rects
      .map((rect) => {
        const left = fmt(rect.xMm);
        const right = fmt(rect.xMm + Math.max(0.05, rect.wMm));
        return `M${left} ${fmt(rect.yMm)}H${right}V${fmt(rect.yMm + rect.hMm)}H${left}Z`;
      })
      .join('');
    parts.push(`<path d="${d}" fill="${esc(p.color)}"/>`);
  }
  if (p.caption) {
    const captionFont = getFont(p.caption.fontToken);
    const sizeMm = ptToMm(p.caption.sizePt);
    parts.push(
      `<text x="${fmt(p.frame.xMm + p.frame.wMm / 2)}" y="${fmt(
        p.caption.yMm + baselineInLineBox(p.caption.fontToken, sizeMm, CAPTION_LINE_HEIGHT),
      )}" font-family="${esc(captionFont.cssStack)}" font-size="${fmt(
        sizeMm,
      )}" fill="${esc(p.color)}" text-anchor="middle" letter-spacing="${fmt(sizeMm * CAPTION_TRACKING_EM)}" xml:space="preserve">${esc(
        p.caption.text,
      )}</text>`,
    );
  }
  return groupWrap(parts.join(''), p.frame, p.opacity);
}

function flipTransform(adjust: ImageAdjust | undefined, frame: Frame): string | null {
  if (!adjust?.flipH && !adjust?.flipV) return null;
  const cx = frame.xMm + frame.wMm / 2;
  const cy = frame.yMm + frame.hMm / 2;
  const tx = adjust.flipH ? 2 * cx : 0;
  const ty = adjust.flipV ? 2 * cy : 0;
  return (
    `translate(${fmt(tx)} ${fmt(ty)}) ` + `scale(${adjust.flipH ? -1 : 1} ${adjust.flipV ? -1 : 1})`
  );
}

function imageSvg(p: ResolvedImagePrimitive): string {
  if (!p.src) return '';
  const preserve =
    p.fit === 'contain' ? 'xMidYMid meet' : p.fit === 'cover' ? 'xMidYMid slice' : 'none';
  const id = safeId(p.elementId);
  const clipId = `image-clip-${id}`;
  const clip =
    p.radiusMm > 0
      ? `<defs><clipPath id="${clipId}" clipPathUnits="userSpaceOnUse">${roundedRectSvg(
          p.frame.xMm,
          p.frame.yMm,
          p.frame.wMm,
          p.frame.hMm,
          p.radiusMm,
          '#ffffff',
        )}</clipPath></defs>`
      : '';

  const adjust = isNeutralAdjust(p.adjust) ? undefined : p.adjust;
  const adjustId = `image-adjust-${id}`;
  const filterDefs =
    adjust && cssFilterFor(adjust) !== undefined ? defsWrap([svgFilterFor(adjust, adjustId)]) : '';
  const flip = flipTransform(adjust, p.frame);

  const image =
    `<image href="${esc(p.src)}" x="${fmt(p.frame.xMm)}" y="${fmt(p.frame.yMm)}"` +
    ` width="${fmt(p.frame.wMm)}" height="${fmt(p.frame.hMm)}" preserveAspectRatio="${preserve}"` +
    (filterDefs ? ` filter="url(#${adjustId})"` : '') +
    (flip ? ` transform="${flip}"` : '') +
    (p.radiusMm > 0 ? ` clip-path="url(#${clipId})"` : '') +
    '/>';
  return groupWrap(clip + filterDefs + image, p.frame, p.opacity);
}

function primitiveSvg(primitive: ResolvedPrimitive): string {
  switch (primitive.kind) {
    case 'text':
      return textSvg(primitive);
    case 'rect': {
      const paint = shapePaint(
        primitive.elementId,
        primitive.frame,
        primitive.fill,
        primitive.gradient,
        primitive.shadow,
      );
      return groupWrap(
        paint.defs +
          roundedRectSvg(
            primitive.frame.xMm,
            primitive.frame.yMm,
            primitive.frame.wMm,
            primitive.frame.hMm,
            primitive.radiusMm,
            paint.fill,
            strokeAttrs(primitive.stroke) + paint.filterAttr,
          ),
        primitive.frame,
        primitive.opacity,
      );
    }
    case 'ellipse': {
      const { frame } = primitive;
      const paint = shapePaint(
        primitive.elementId,
        frame,
        primitive.fill,
        primitive.gradient,
        primitive.shadow,
      );
      const ellipse =
        `<ellipse cx="${fmt(frame.xMm + frame.wMm / 2)}" cy="${fmt(frame.yMm + frame.hMm / 2)}"` +
        ` rx="${fmt(frame.wMm / 2)}" ry="${fmt(frame.hMm / 2)}"` +
        ` fill="${paint.fill ? esc(paint.fill) : 'none'}"${strokeAttrs(primitive.stroke)}${paint.filterAttr}/>`;
      return groupWrap(paint.defs + ellipse, frame, primitive.opacity);
    }
    case 'polygon': {
      const points = primitive.points.map((pt) => `${fmt(pt.xMm)},${fmt(pt.yMm)}`).join(' ');
      const paint = shapePaint(
        primitive.elementId,
        primitive.frame,
        primitive.fill,
        primitive.gradient,
        primitive.shadow,
      );
      // Faded as one group with its shadow, like a rect or an ellipse, so the
      // shadow stays hidden behind the fill.
      const polygon =
        `<polygon points="${points}" fill="${paint.fill ? esc(paint.fill) : 'none'}"` +
        `${strokeAttrs(primitive.stroke)}${paint.filterAttr}/>`;
      return groupWrap(paint.defs + polygon, primitive.frame, primitive.opacity);
    }
    case 'line': {
      const line =
        `<line x1="${fmt(primitive.x1Mm)}" y1="${fmt(primitive.y1Mm)}"` +
        ` x2="${fmt(primitive.x2Mm)}" y2="${fmt(primitive.y2Mm)}"${strokeAttrs(primitive.stroke)}/>`;
      return groupWrap(line, primitive.frame, primitive.opacity);
    }
    case 'image':
      return imageSvg(primitive);
    case 'modules':
      return modulesSvg(primitive);
  }
}

export interface ShadowRaster {
  svg: string;
  /** Where the image lands in label mm, unrotated. */
  frame: Frame;
  widthPx: number;
  heightPx: number;
}

const SHADOW_MAX_PX = 4096;

/** Below this blur (sigma 0.1 mm) a print shadow stays a hard vector copy. */
export const SHADOW_RASTER_MIN_BLUR_MM: Mm = 0.2;

type ShadowedShape = Extract<ResolvedPrimitive, { kind: 'rect' | 'ellipse' | 'polygon' }>;

/**
 * A shape's ink ends at its outline, so its blurred copy needs no room for
 * spill: the outline (and a polygon's mitred corners, up to the SVG miter
 * limit of 4 half-widths) grown by the offset and 3 sigma.
 */
function shapeShadowRegion(shadow: DropShadow, shape: ShadowedShape): Frame {
  const { frame } = shape;
  let left = frame.xMm;
  let top = frame.yMm;
  let right = frame.xMm + frame.wMm;
  let bottom = frame.yMm + frame.hMm;
  if (shape.kind === 'polygon') {
    for (const point of shape.points) {
      left = Math.min(left, point.xMm);
      top = Math.min(top, point.yMm);
      right = Math.max(right, point.xMm);
      bottom = Math.max(bottom, point.yMm);
    }
  }
  const strokeMm = shape.stroke ? Math.max(0.05, shape.stroke.widthMm) : 0;
  const reach = shadowSigma(shadow) * 3 + (shape.kind === 'polygon' ? strokeMm * 2 : strokeMm / 2);
  const padX = Math.abs(shadow.dxMm) + reach;
  const padY = Math.abs(shadow.dyMm) + reach;
  return {
    xMm: left - padX,
    yMm: top - padY,
    wMm: right - left + padX * 2,
    hMm: bottom - top + padY * 2,
  };
}

/**
 * A blurred shadow on its own, for print, which cannot blur: the primitive's
 * silhouette through the steps feDropShadow takes, left unrotated and unfaded
 * for the PDF to rotate and fade with the primitive. Text keeps the export
 * filter's roomy region for glyphs that spill past the frame; a shape is cut
 * to its own ink.
 */
export function blurredShadowSvg(
  primitive: ResolvedPrimitive,
  fontCss?: string,
): ShadowRaster | null {
  if (!('shadow' in primitive) || !primitive.shadow) return null;
  const { shadow } = primitive;
  if (!(shadow.blurMm >= SHADOW_RASTER_MIN_BLUR_MM)) return null;
  const sigma = shadowSigma(shadow);
  const text = primitive.kind === 'text';
  const frame = text ? shadowRegion(shadow, primitive.frame) : shapeShadowRegion(shadow, primitive);
  // Blur leaves nothing finer than sigma to resolve, so softer shadows go
  // coarser. Text keeps a wide region, so it takes two pixels a sigma, which
  // still smooths the blur, where a shape takes three.
  const pxPerMm = Math.min(
    text ? 8 : 12,
    Math.max(text ? 3 : 4, (text ? 2 : 3) / sigma),
    SHADOW_MAX_PX / Math.max(frame.wMm, frame.hMm),
  );
  const widthPx = Math.max(1, Math.round(frame.wMm * pxPerMm));
  const heightPx = Math.max(1, Math.round(frame.hMm * pxPerMm));
  const bare = {
    ...primitive,
    frame: { ...primitive.frame, rotationDeg: undefined },
    opacity: 1,
    shadow: undefined,
  };
  const silhouette =
    bare.kind === 'text' && bare.background
      ? { ...bare, background: { ...bare.background, fill: 'none' } }
      : bare;
  const svg =
    `<svg xmlns="http://www.w3.org/2000/svg" width="${widthPx}" height="${heightPx}"` +
    ` viewBox="${fmt(frame.xMm)} ${fmt(frame.yMm)} ${fmt(frame.wMm)} ${fmt(frame.hMm)}"` +
    ' preserveAspectRatio="none">' +
    (fontCss ? `<defs><style>${fontCss}</style></defs>` : '') +
    `<defs>${filterOpen('shadow', frame)}` +
    `<feGaussianBlur in="SourceAlpha" stdDeviation="${fmt(sigma)}"/>` +
    `<feOffset dx="${fmt(shadow.dxMm)}" dy="${fmt(shadow.dyMm)}" result="shadow"/>` +
    `<feFlood flood-color="${esc(shadow.color)}"/>` +
    '<feComposite in2="shadow" operator="in"/></filter></defs>' +
    `<g filter="url(#shadow)">${primitiveSvg(silhouette)}</g></svg>`;
  return { svg, frame, widthPx, heightPx };
}

export function labelToSvg(resolved: ResolvedLabel, opts?: LabelSvgOptions): string {
  const w = resolved.widthMm;
  const h = resolved.heightMm;
  const parts: string[] = [];

  parts.push(
    `<svg xmlns="http://www.w3.org/2000/svg" width="${fmt(w)}mm" height="${fmt(h)}mm" viewBox="0 0 ${fmt(w)} ${fmt(h)}">`,
  );
  if (opts?.fontCss) {
    parts.push(`<defs><style>${opts.fontCss}</style></defs>`);
  }

  const { background } = resolved;
  const radius = background.radiusMm ?? 0;
  // The canvas clips everything to its rounded corners, the border's outer half
  // included, so the export clips to the same outline.
  const clipped = Math.min(radius, w / 2, h / 2) > 0.01;
  if (clipped) {
    parts.push(
      '<defs><clipPath id="label-clip" clipPathUnits="userSpaceOnUse">' +
        roundedRectSvg(0, 0, w, h, radius, '#ffffff') +
        '</clipPath></defs><g clip-path="url(#label-clip)">',
    );
  }
  if (opts?.background !== false) {
    let fill = background.fill;
    if (background.gradient) {
      const frame: Frame = { xMm: 0, yMm: 0, wMm: w, hMm: h };
      parts.push(defsWrap([linearGradientSvg('label-background', background.gradient, frame)]));
      fill = 'url(#label-background)';
    }
    parts.push(roundedRectSvg(0, 0, w, h, radius, fill));
  }
  // The border is an independent property: a transparent export drops the fill
  // but keeps the outline the screen and every other export draw.
  if (background.borderColor) {
    const borderAttrs = ` stroke="${esc(background.borderColor)}" stroke-width="${fmt(
      Math.max(0.05, background.borderWidthMm ?? 0.3),
    )}"`;
    parts.push(roundedRectSvg(0, 0, w, h, radius, undefined, borderAttrs));
  }

  for (const primitive of resolved.primitives) {
    parts.push(primitiveSvg(primitive));
  }

  if (resolved.punchHole) {
    const hole = resolved.punchHole;
    const r = hole.diameterMm / 2;
    const cx = hole.align === 'left' ? 4 + r : hole.align === 'right' ? w - 4 - r : w / 2;
    parts.push(
      `<circle cx="${fmt(cx)}" cy="${fmt(hole.offsetMm)}" r="${fmt(r)}" fill="#ffffff"` +
        ` fill-opacity="0.7" stroke="#111418" stroke-opacity="0.45" stroke-width="0.2"` +
        ` stroke-dasharray="1 1"/>`,
    );
  }

  if (resolved.foldLine) {
    parts.push(
      `<line x1="${fmt(w / 2)}" y1="0" x2="${fmt(w / 2)}" y2="${fmt(h)}" stroke="#111418"` +
        ` stroke-opacity="0.35" stroke-width="0.2" stroke-dasharray="1.5 1"/>`,
    );
  }

  if (clipped) parts.push('</g>');
  parts.push('</svg>');
  return parts.join('');
}
