import QRCode from 'qrcode';
import { QUIET_ZONE, encodeBarcode } from '../barcode.mjs';
import { FONTS, MM_PER_PT, escapeXml, num, ptToMm } from './fonts.mjs';

export class Svg {
  constructor(prefix) {
    this.prefix = prefix;
    this.defs = [];
    this.count = 0;
  }

  id(kind) {
    this.count += 1;
    return `${this.prefix}-${kind}${this.count}`;
  }

  /** A fill attribute value, adding a gradient definition when the paint has one. */
  paint(fill, gradient) {
    if (!gradient) return fill === 'transparent' ? 'none' : fill;
    const id = this.id('g');
    const radians = (gradient.angleDeg * Math.PI) / 180;
    const dx = Math.cos(radians) / 2;
    const dy = Math.sin(radians) / 2;
    this.defs.push(
      `<linearGradient id="${id}" x1="${num(0.5 - dx)}" y1="${num(0.5 - dy)}" x2="${num(0.5 + dx)}" y2="${num(0.5 + dy)}"><stop offset="0" stop-color="${escapeXml(gradient.from)}"/><stop offset="1" stop-color="${escapeXml(gradient.to)}"/></linearGradient>`,
    );
    return `url(#${id})`;
  }

  shadow(shadow) {
    if (!shadow || (shadow.dxMm === 0 && shadow.dyMm === 0 && !(shadow.blurMm > 0))) return '';
    const id = this.id('s');
    this.defs.push(
      `<filter id="${id}" x="-50%" y="-50%" width="200%" height="200%"><feDropShadow dx="${num(shadow.dxMm)}" dy="${num(shadow.dyMm)}" stdDeviation="${num(Math.max(0, shadow.blurMm) / 2)}" flood-color="${escapeXml(shadow.color)}"/></filter>`,
    );
    return ` filter="url(#${id})"`;
  }
}

export function strokeAttrs(stroke) {
  if (!stroke || !(stroke.widthMm > 0)) return '';
  const width = stroke.widthMm;
  const dash =
    stroke.dash === 'dashed'
      ? ` stroke-dasharray="${num(width * 3)} ${num(width * 2)}"`
      : stroke.dash === 'dotted'
        ? ` stroke-dasharray="0 ${num(width * 2)}" stroke-linecap="round"`
        : '';
  return ` stroke="${escapeXml(stroke.color)}" stroke-width="${num(width)}"${dash}`;
}

export function starburst(frame, points, inner = 0.62) {
  const cx = frame.xMm + frame.wMm / 2;
  const cy = frame.yMm + frame.hMm / 2;
  const total = Math.max(5, points) * 2;
  return Array.from({ length: total }, (_, i) => {
    const angle = (Math.PI * 2 * i) / total - Math.PI / 2;
    const scale = i % 2 === 0 ? 1 : inner;
    return [
      cx + Math.cos(angle) * (frame.wMm / 2) * scale,
      cy + Math.sin(angle) * (frame.hMm / 2) * scale,
    ];
  });
}

export function outline(element) {
  const { xMm: x, yMm: y, wMm: w, hMm: h } = element.frame;
  switch (element.shape) {
    case 'path':
      return (element.vertices ?? []).length >= 3
        ? element.vertices.map((v) => [
            x + Math.min(1, Math.max(0, v.x)) * w,
            y + Math.min(1, Math.max(0, v.y)) * h,
          ])
        : null;
    case 'starburst':
      return starburst(element.frame, element.points ?? 12);
    case 'star':
      return starburst(element.frame, 5);
    case 'ribbon': {
      const notch = Math.min(w * 0.12, h / 2);
      return [
        [x, y],
        [x + w, y],
        [x + w - notch, y + h / 2],
        [x + w, y + h],
        [x, y + h],
        [x + notch, y + h / 2],
      ];
    }
    case 'triangle':
      return [
        [x + w / 2, y],
        [x + w, y + h],
        [x, y + h],
      ];
    case 'diamond':
      return [
        [x + w / 2, y],
        [x + w, y + h / 2],
        [x + w / 2, y + h],
        [x, y + h / 2],
      ];
    case 'rect':
    case 'ellipse':
    case 'pill':
    case 'ring':
      return null;
    default:
      throw new Error(
        `The gallery renderer cannot draw a "${element.shape}" shape yet (${element.id}).`,
      );
  }
}

export function shapeSvg(element, svg) {
  const { xMm: x, yMm: y, wMm: w, hMm: h } = element.frame;
  const fill = svg.paint(element.fill, element.gradient);
  const common = `${strokeAttrs(element.stroke)}${svg.shadow(element.shadow)}`;
  const points = outline(element);
  if (points) {
    return `<polygon points="${points.map(([px, py]) => `${num(px)},${num(py)}`).join(' ')}" fill="${fill}"${common}/>`;
  }
  if (element.shape === 'ellipse' || element.shape === 'ring') {
    const ringStroke =
      element.shape === 'ring'
        ? strokeAttrs(element.stroke ?? { color: element.fill, widthMm: Math.min(w, h) * 0.1 })
        : '';
    return `<ellipse cx="${num(x + w / 2)}" cy="${num(y + h / 2)}" rx="${num(w / 2)}" ry="${num(h / 2)}" fill="${element.shape === 'ring' ? 'none' : fill}"${element.shape === 'ring' ? ringStroke + svg.shadow(element.shadow) : common}/>`;
  }
  const radius =
    element.shape === 'pill' ? Math.min(w, h) / 2 : Math.min(element.radiusMm ?? 0, w / 2, h / 2);
  return `<rect x="${num(x)}" y="${num(y)}" width="${num(w)}" height="${num(h)}" rx="${num(radius)}" fill="${fill}"${common}/>`;
}

export function lineSvg(element) {
  const { xMm: x, yMm: y, wMm: w, hMm: h } = element.frame;
  const [x1, y1, x2, y2] =
    element.orientation === 'horizontal'
      ? [x, y + h / 2, x + w, y + h / 2]
      : [x + w / 2, y, x + w / 2, y + h];
  return `<line x1="${num(x1)}" y1="${num(y1)}" x2="${num(x2)}" y2="${num(y2)}"${strokeAttrs(element.stroke)}/>`;
}

export function imageSvg(element, svg) {
  const { xMm: x, yMm: y, wMm: w, hMm: h } = element.frame;
  const radius = Math.min(element.radiusMm ?? 0, w / 2, h / 2);
  const clip = svg.id('c');
  svg.defs.push(
    `<clipPath id="${clip}"><rect x="${num(x)}" y="${num(y)}" width="${num(w)}" height="${num(h)}" rx="${num(radius)}"/></clipPath>`,
  );
  const icon = Math.min(w, h) * 0.32;
  const ix = x + (w - icon) / 2;
  const iy = y + (h - icon) / 2;
  return (
    `<g clip-path="url(#${clip})"><rect x="${num(x)}" y="${num(y)}" width="${num(w)}" height="${num(h)}" fill="#e9edf2"/>` +
    `<g fill="#aab4c1"><circle cx="${num(ix + icon * 0.7)}" cy="${num(iy + icon * 0.28)}" r="${num(icon * 0.12)}"/>` +
    `<polygon points="${num(ix)},${num(iy + icon)} ${num(ix + icon * 0.38)},${num(iy + icon * 0.42)} ${num(ix + icon * 0.62)},${num(iy + icon * 0.76)} ${num(ix + icon * 0.78)},${num(iy + icon * 0.58)} ${num(ix + icon)},${num(iy + icon)}"/></g></g>`
  );
}

export function barcodeSvg(element, product) {
  const { xMm: x, yMm: y, wMm: w, hMm: h } = element.frame;
  const value = (element.source === 'literal' ? element.literal : product[element.source]) ?? '';
  const { bits, text } = encodeBarcode(value, element.symbology);
  const quiet = element.quietZone ? QUIET_ZONE[element.symbology] : { left: 0, right: 0 };
  const module = w / (bits.length + quiet.left + quiet.right);
  const captionPt = element.showText
    ? Math.max(4, Math.min(module * 7, h * 0.24, w / (text.length * 0.67)) / MM_PER_PT)
    : 0;
  const barsH = h - ptToMm(captionPt) * 1.1;
  let out = `<rect x="${num(x)}" y="${num(y)}" width="${num(w)}" height="${num(h)}" fill="${escapeXml(element.background)}"/>`;
  let path = '';
  for (let i = 0; i < bits.length;) {
    if (bits[i] !== '1') {
      i += 1;
      continue;
    }
    let run = 1;
    while (bits[i + run] === '1') run += 1;
    path += `M${num(x + (quiet.left + i) * module)} ${num(y)}h${num(run * module)}v${num(barsH)}h${num(-run * module)}z`;
    i += run;
  }
  out += `<path d="${path}" fill="${escapeXml(element.color)}"/>`;
  if (captionPt > 0) {
    out += `<text x="${num(x + w / 2)}" y="${num(y + h - ptToMm(captionPt) * 0.15)}" text-anchor="middle" font-family="${escapeXml(FONTS.inter.stack)}" font-size="${num(ptToMm(captionPt))}" letter-spacing="${num(ptToMm(captionPt) * 0.12)}" fill="${escapeXml(element.color)}">${escapeXml(text)}</text>`;
  }
  return out;
}

export function qrSvg(element, product) {
  const { xMm: x, yMm: y, wMm: w, hMm: h } = element.frame;
  const value =
    (element.source === 'literal' ? element.literal : product[element.source]) || 'SKU-1042';
  const { modules } = QRCode.create(value, { errorCorrectionLevel: element.ecLevel });
  const count = modules.size + element.margin * 2;
  const side = Math.min(w, h);
  const cell = side / count;
  const left = x + (w - side) / 2;
  const top = y + (h - side) / 2;
  let path = '';
  for (let row = 0; row < modules.size; row += 1) {
    for (let col = 0; col < modules.size;) {
      if (!modules.get(row, col)) {
        col += 1;
        continue;
      }
      let run = 1;
      while (col + run < modules.size && modules.get(row, col + run)) run += 1;
      path += `M${num(left + (col + element.margin) * cell)} ${num(top + (row + element.margin) * cell)}h${num(run * cell)}v${num(cell)}h${num(-run * cell)}z`;
      col += run;
    }
  }
  return `<rect x="${num(left)}" y="${num(top)}" width="${num(side)}" height="${num(side)}" fill="${escapeXml(element.background)}"/><path d="${path}" fill="${escapeXml(element.color)}"/>`;
}

export function backgroundSvg(element) {
  const background = element.background;
  if (!background) return '';
  const { xMm: x, yMm: y, wMm: w, hMm: h } = element.frame;
  return `<rect x="${num(x)}" y="${num(y)}" width="${num(w)}" height="${num(h)}" rx="${num(Math.min(background.radiusMm, w / 2, h / 2))}" fill="${escapeXml(background.fill)}"/>`;
}
