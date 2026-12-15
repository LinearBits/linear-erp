// A small SVG renderer for the gallery: draws a built template with sample
// product data cleanly composed from tokens, typography, and vector primitives.
import {
  CURRENCIES,
  UNITS,
  bindText,
  containsArabic,
  isRtl,
  moneyParts,
  sampleContext,
  toArabicDigits,
  unitPriceMinor,
} from './render/tokens.mjs';
import { FONTS, anchorFor, escapeXml, fitText, fontFor, num, printedCase, ptToMm, typeAttrs, widthMm } from './render/fonts.mjs';
import { Svg, backgroundSvg, barcodeSvg, imageSvg, lineSvg, qrSvg, shapeSvg } from './render/primitives.mjs';

export { sampleContext };

function textSvg(element, ctx, svg) {
  const style = element.style;
  const arabicNumerals = style.rtl === true || containsArabic(element.content);
  const text = printedCase(bindText(element.content, ctx, arabicNumerals), style).trim();
  if (!text) return '';
  const rtl = isRtl(style.rtl, text);
  const align = rtl && style.rtl === undefined && style.align === 'left' ? 'right' : style.align;
  const font = fontFor(style.fontToken, text);
  const letterSpacing = containsArabic(text) ? 0 : (style.letterSpacing ?? 0);
  const padding = element.background?.paddingMm ?? 0;
  const { xMm, yMm, wMm, hMm } = element.frame;
  const innerW = Math.max(1, wMm - padding * 2);
  const innerH = Math.max(1, hMm - padding * 2);
  const { lines, sizePt } = fitText(text, innerW, innerH, style, font, letterSpacing);
  const em = ptToMm(sizePt);
  const lineBox = em * style.lineHeight;
  const block = lineBox * lines.length;
  const top =
    style.valign === 'top'
      ? yMm + padding
      : style.valign === 'bottom'
        ? yMm + hMm - padding - block
        : yMm + padding + (innerH - block) / 2;
  const baseline = (em * (style.lineHeight + FONTS[font].ascent - FONTS[font].descent)) / 2;
  const { x, anchor } = anchorFor(align, rtl, xMm + padding, innerW);
  const scale = sizePt / style.sizePt;
  const attrs = typeAttrs(style, font, sizePt, svg, scale);
  const spacing = letterSpacing ? ` letter-spacing="${num((letterSpacing / 1000) * em)}"` : '';
  const body = lines
    .map(
      (line, i) =>
        `<text x="${num(x)}" y="${num(top + i * lineBox + baseline)}" text-anchor="${anchor}"${rtl ? ' direction="rtl"' : ''}${spacing}${attrs}>${escapeXml(line)}</text>`,
    )
    .join('');
  const box = { left: xMm + padding, top: yMm + padding, width: innerW, height: innerH };
  return backgroundSvg(element) + (style.autoFit ? refitGroup(body, box, style, font, em) : body);
}

function refitGroup(body, box, style, font, em) {
  const fit = [
    box.width,
    box.height,
    box.top,
    style.lineHeight,
    FONTS[font].ascent,
    FONTS[font].descent,
    em,
  ];
  return `<g data-fit="${fit.map(num).join(' ')}" data-valign="${style.valign}">${body}</g>`;
}

const PRICE_DEMO = { price: 4999, oldPrice: 6999, saveAmount: 2000, unitPrice: 9998 };

function priceAmount(element, { product, settings }) {
  const unit = UNITS[product.unit];
  const arabic = element.style.arabicNumerals === true;
  switch (element.field) {
    case 'price':
      return { minor: product.price, suffix: '' };
    case 'oldPrice':
      return { minor: product.oldPrice ?? null, suffix: '' };
    case 'saveAmount':
      return {
        minor: product.oldPrice > product.price ? product.oldPrice - product.price : null,
        suffix: '',
      };
    case 'unitPrice': {
      const resolved = settings.showUnitPrice ? unitPriceMinor(product) : null;
      return resolved
        ? {
            minor: resolved.minor,
            suffix: arabic ? (resolved.label === 'kg' ? '/كجم' : '/لتر') : `/${resolved.label}`,
          }
        : { minor: null, suffix: '' };
    }
    case 'pricePerPack': {
      if (!unit) return { minor: product.price, suffix: '' };
      const qty = product.packQty;
      if (qty === undefined && (product.unit === 'g' || product.unit === 'ml'))
        return { minor: product.price, suffix: '' };
      if (qty === undefined || qty === 1)
        return { minor: product.price, suffix: `/${arabic ? unit.shortAr : unit.short}` };
      return {
        minor: product.price,
        suffix: arabic ? `/${toArabicDigits(String(qty))} ${unit.shortAr}` : `/${qty}${unit.short}`,
      };
    }
    case 'multiBuyPrice':
    case 'multiBuyUnit': {
      const deal = product.multiBuy;
      if (!deal) return { minor: null, suffix: '', noDemo: true };
      return element.field === 'multiBuyPrice'
        ? { minor: deal.price, suffix: '' }
        : { minor: Math.round(deal.price / deal.qty), suffix: arabic ? ' للقطعة' : ' each' };
    }
    default:
      return { minor: null, suffix: '' };
  }
}

function priceSvg(element, ctx, svg) {
  const style = element.style;
  const amount = priceAmount(element, ctx);
  const demoScale = 10 ** (CURRENCIES[ctx.settings.currency].minor - 2);
  const minor =
    amount.minor ??
    (amount.noDemo
      ? null
      : Math.round((PRICE_DEMO[element.field] ?? PRICE_DEMO.price) * demoScale));
  if (minor === null) return '';
  const arabic = style.arabicNumerals === true;
  const parts = moneyParts(minor, ctx.settings.currency, {
    locale: ctx.settings.locale,
    arabic,
    display: style.currencyDisplay,
  });
  const runs = [];
  const push = (text, scale, role) => {
    if (text !== '') runs.push({ text: printedCase(text, style), scale, rise: 0, role });
  };
  const symbolScale = style.centsStyle === 'superscript' ? style.centsScale : 1;
  const spaced = style.currencyDisplay === 'word' || style.currencyDisplay === 'code';
  if (parts.symbol && style.currencyPosition === 'before') {
    push(parts.symbol, symbolScale, 'currency');
    if (spaced) push(' ', symbolScale);
  }
  push(parts.whole, 1, 'amount');
  const showCents = !(style.hideZeroCents && /^[0٠]+$/.test(parts.cents));
  let raised = null;
  if (showCents && style.centsStyle === 'inline') push(parts.separator + parts.cents, 1, 'amount');
  else if (showCents && style.centsStyle === 'superscript' && parts.cents !== '') {
    push(parts.cents, style.centsScale, 'amount');
    raised = runs.at(-1);
  }
  if (parts.symbol && style.currencyPosition === 'after') {
    if (spaced) push(' ', symbolScale);
    push(parts.symbol, symbolScale, 'currency');
  }
  if (amount.suffix) push(amount.suffix, Math.min(1, style.centsScale + 0.1));
  const flat = runs.map((run) => run.text).join('');
  const font = fontFor(style.fontToken, flat);
  const rtl = arabic || style.rtl === true || containsArabic(flat);
  const letterSpacing = containsArabic(flat) ? 0 : (style.letterSpacing ?? 0);
  const padding = element.background?.paddingMm ?? 0;
  const { xMm, yMm, wMm, hMm } = element.frame;
  const innerW = Math.max(1, wMm - padding * 2);
  const innerH = Math.max(1, hMm - padding * 2);
  const lineWidth = (sizePt) =>
    runs.reduce(
      (total, run) =>
        total +
        widthMm(run.text, font, style.weight, sizePt * run.scale) +
        (ptToMm(sizePt) * letterSpacing * [...run.text].length) / 1000,
      0,
    );
  let sizePt = style.sizePt;
  if (style.autoFit !== false) {
    for (
      let step = 0;
      step < 200 &&
      sizePt > 4 &&
      (lineWidth(sizePt) > innerW || ptToMm(sizePt * style.lineHeight) > innerH);
      step += 1
    ) {
      sizePt = Math.max(4, sizePt * 0.96);
    }
  }
  if (raised) raised.rise = ptToMm(sizePt * (1 - style.centsScale) * FONTS[font].figure);
  const em = ptToMm(sizePt);
  const lineBox = em * style.lineHeight;
  const top =
    style.valign === 'top'
      ? yMm + padding
      : style.valign === 'bottom'
        ? yMm + hMm - padding - lineBox
        : yMm + padding + (innerH - lineBox) / 2;
  const baseline = top + (em * (style.lineHeight + FONTS[font].ascent - FONTS[font].descent)) / 2;
  const align = rtl && style.rtl === undefined && style.align === 'left' ? 'right' : style.align;
  const { x, anchor } = anchorFor(align, rtl, xMm + padding, innerW);
  const strike = { ...style, strikethrough: style.strikethrough || element.field === 'oldPrice' };
  const spacing = letterSpacing ? ` letter-spacing="${num((letterSpacing / 1000) * em)}"` : '';
  let shift = 0;
  const spans = runs
    .map((run) => {
      const dy = -run.rise - shift;
      shift = -run.rise;
      return `<tspan font-size="${num(ptToMm(sizePt * run.scale))}"${dy ? ` dy="${num(dy)}"` : ''}>${escapeXml(run.text)}</tspan>`;
    })
    .join('');
  const text = `<text x="${num(x)}" y="${num(baseline)}" text-anchor="${anchor}"${rtl ? ' direction="rtl"' : ''}${spacing}${typeAttrs(strike, font, sizePt, svg, sizePt / style.sizePt)} xml:space="preserve">${spans}</text>`;
  const box = { left: xMm + padding, top: yMm + padding, width: innerW, height: innerH };
  return (
    backgroundSvg(element) +
    (style.autoFit !== false ? refitGroup(text, box, style, font, em) : text)
  );
}

function elementSvg(element, ctx, svg) {
  switch (element.type) {
    case 'shape':
      return shapeSvg(element, svg);
    case 'line':
      return lineSvg(element);
    case 'image':
      return imageSvg(element, svg);
    case 'barcode':
      return barcodeSvg(element, ctx.product);
    case 'qrcode':
      return qrSvg(element, ctx.product);
    case 'text':
      return textSvg(element, ctx, svg);
    case 'price':
      return priceSvg(element, ctx, svg);
    default:
      throw new Error(
        `The gallery renderer cannot draw a "${element.type}" element (${element.id}).`,
      );
  }
}

export function renderLabel(template, theme, { size, ...ctx }, { idPrefix, title, box } = {}) {
  const built = template.build(size, theme);
  const svg = new Svg(idPrefix ?? `${template.id}-${theme.id}`);
  const { widthMm: w, heightMm: h } = size;
  const background = built.background;
  const radius = Math.min(background.radiusMm ?? 0, w / 2, h / 2);
  const clip = svg.id('label');
  svg.defs.push(
    `<clipPath id="${clip}"><rect width="${num(w)}" height="${num(h)}" rx="${num(radius)}"/></clipPath>`,
  );
  let body = `<rect width="${num(w)}" height="${num(h)}" fill="${svg.paint(background.fill, background.gradient)}"/>`;
  for (const element of built.elements) {
    if (element.hidden) continue;
    let drawn;
    try {
      drawn = elementSvg(element, ctx, svg);
    } catch (error) {
      throw new Error(`${template.id}/${theme.id}/${element.id}: ${error.message}`);
    }
    if (!drawn) continue;
    const { xMm, yMm, wMm, hMm, rotationDeg } = element.frame;
    const rotate = rotationDeg
      ? ` transform="rotate(${num(rotationDeg)} ${num(xMm + wMm / 2)} ${num(yMm + hMm / 2)})"`
      : '';
    const opacity =
      element.opacity !== undefined && element.opacity < 1
        ? ` opacity="${num(element.opacity)}"`
        : '';
    body += rotate || opacity ? `<g${rotate}${opacity}>${drawn}</g>` : drawn;
  }
  if (built.foldLine) {
    body += `<line x1="0" y1="${num(h / 2)}" x2="${num(w)}" y2="${num(h / 2)}" stroke="#8b96a5" stroke-width="0.2" stroke-dasharray="1 0.8"/>`;
  }
  if (built.punchHole) {
    const hole = built.punchHole;
    const r = hole.diameterMm / 2;
    const cx =
      hole.align === 'left' ? hole.offsetMm : hole.align === 'right' ? w - hole.offsetMm : w / 2;
    body += `<circle cx="${num(cx)}" cy="${num(hole.offsetMm)}" r="${num(r)}" fill="#ffffff" stroke="#8b96a5" stroke-width="0.2"/>`;
  }
  const border =
    background.borderWidthMm > 0 && background.borderColor
      ? `<rect x="${num(background.borderWidthMm / 2)}" y="${num(background.borderWidthMm / 2)}" width="${num(w - background.borderWidthMm)}" height="${num(h - background.borderWidthMm)}" rx="${num(Math.max(0, radius - background.borderWidthMm / 2))}" fill="none" stroke="${escapeXml(background.borderColor)}" stroke-width="${num(background.borderWidthMm)}"/>`
      : '';
  const label = title ? ` role="img" aria-label="${escapeXml(title)}"` : ' aria-hidden="true"';
  // Scaled into a box in CSS pixels when given one, otherwise printed at size.
  const fit = box ? Math.min(box.width / w, box.height / h) : 0;
  const dimensions = box
    ? `width="${Math.round(w * fit)}" height="${Math.round(h * fit)}"`
    : `width="${num(w)}mm" height="${num(h)}mm"`;
  return (
    `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${num(w)} ${num(h)}" ${dimensions}${label}>` +
    `<defs>${svg.defs.join('')}</defs><g clip-path="url(#${clip})">${body}${border}</g></svg>`
  );
}
