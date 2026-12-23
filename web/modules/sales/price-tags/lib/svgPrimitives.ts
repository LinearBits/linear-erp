import type { DropShadow, Frame, Gradient, ImageAdjust, Mm, Stroke } from '../types';
import { gradientVector } from './gradient';

export function fmt(value: number): string {
  const rounded = Math.round(value * 1000) / 1000;
  return Object.is(rounded, -0) ? '0' : String(rounded);
}

/** Characters XML 1.0 forbids: one of them fails the whole document. */
const XML_FORBIDDEN =
  // eslint-disable-next-line no-control-regex -- XML 1.0 forbids these characters; finding them is the point.
  /[\u0000-\u0008\u000b\u000c\u000e-\u001f\ufffe\uffff]|[\ud800-\udbff](?![\udc00-\udfff])|(?<![\ud800-\udbff])[\udc00-\udfff]/g;

export function esc(text: string): string {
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

export function strokeAttrs(stroke: Stroke | undefined): string {
  if (!stroke) return '';
  const dash = dashArray(stroke.dash);
  return (
    ` stroke="${esc(stroke.color)}" stroke-width="${fmt(Math.max(0.05, stroke.widthMm))}"` +
    (dash ? ` stroke-dasharray="${dash}"` : '')
  );
}

export function safeId(elementId: string): string {
  return elementId.replace(/[^a-zA-Z0-9_-]/g, '-');
}

export function defsWrap(parts: string[]): string {
  return parts.length > 0 ? `<defs>${parts.join('')}</defs>` : '';
}

/** CSS blur radius is twice the Gaussian deviation the filter primitive takes. */
export function shadowSigma(shadow: DropShadow): Mm {
  return Math.max(0, shadow.blurMm) / 2;
}

export function shadowRegion(shadow: DropShadow, frame: Frame): Frame {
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

export function filterOpen(id: string, region: Frame): string {
  return (
    `<filter id="${id}" filterUnits="userSpaceOnUse"` +
    ` x="${fmt(region.xMm)}" y="${fmt(region.yMm)}"` +
    ` width="${fmt(region.wMm)}" height="${fmt(region.hMm)}"` +
    ' color-interpolation-filters="sRGB">'
  );
}

export function dropShadowFilterSvg(id: string, shadow: DropShadow, frame: Frame): string {
  return (
    filterOpen(id, shadowRegion(shadow, frame)) +
    `<feDropShadow dx="${fmt(shadow.dxMm)}" dy="${fmt(shadow.dyMm)}"` +
    ` stdDeviation="${fmt(shadowSigma(shadow))}"` +
    ` flood-color="${esc(shadow.color)}"/></filter>`
  );
}

export function linearGradientSvg(id: string, gradient: Gradient, frame: Frame): string {
  const axis = gradientVector(gradient, frame);
  return (
    `<linearGradient id="${id}" gradientUnits="userSpaceOnUse"` +
    ` x1="${fmt(axis.x1)}" y1="${fmt(axis.y1)}" x2="${fmt(axis.x2)}" y2="${fmt(axis.y2)}">` +
    `<stop offset="0" stop-color="${esc(gradient.from)}"/>` +
    `<stop offset="1" stop-color="${esc(gradient.to)}"/></linearGradient>`
  );
}

export interface ShapePaint {
  defs: string;
  fill: string | undefined;
  filterAttr: string;
}

export function shapePaint(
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

export function groupWrap(content: string, frame: Frame | null, opacity: number): string {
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

export function roundedRectSvg(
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

export function flipTransform(adjust: ImageAdjust | undefined, frame: Frame): string | null {
  if (!adjust?.flipH && !adjust?.flipV) return null;
  const cx = frame.xMm + frame.wMm / 2;
  const cy = frame.yMm + frame.hMm / 2;
  const tx = adjust.flipH ? 2 * cx : 0;
  const ty = adjust.flipV ? 2 * cy : 0;
  return (
    `translate(${fmt(tx)} ${fmt(ty)}) ` + `scale(${adjust.flipH ? -1 : 1} ${adjust.flipV ? -1 : 1})`
  );
}
