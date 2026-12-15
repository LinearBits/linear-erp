import { ARABIC, containsArabic } from './tokens.mjs';

export const MM_PER_PT = 25.4 / 72;

export const ptToMm = (pt) => pt * MM_PER_PT;

export const widths = (digit, upper, lower, space, punct, wide, arabic) => ({
  digit,
  upper,
  lower,
  space,
  punct,
  wide,
  arabic,
});

export const FONTS = {
  inter: {
    stack: "'Inter', system-ui, -apple-system, 'Segoe UI', sans-serif",
    ascent: 1984 / 2048,
    descent: 494 / 2048,
    figure: 1490 / 2048,
    arabic: false,
    regular: widths(0.6, 0.68, 0.55, 0.28, 0.3, 0.86, 0.6),
    bold: widths(0.62, 0.71, 0.58, 0.29, 0.32, 0.9, 0.62),
  },
  archivo: {
    stack: "'Archivo Black', 'Arial Black', Impact, sans-serif",
    ascent: 0.878,
    descent: 0.21,
    figure: 0.688,
    arabic: false,
    regular: widths(0.68, 0.75, 0.63, 0.3, 0.36, 0.95, 0.68),
    bold: widths(0.68, 0.75, 0.63, 0.3, 0.36, 0.95, 0.68),
  },
  oswald: {
    stack: "'Oswald', 'Arial Narrow', sans-serif",
    ascent: 1.193,
    descent: 0.289,
    figure: 0.81,
    arabic: false,
    regular: widths(0.5, 0.55, 0.46, 0.22, 0.25, 0.72, 0.5),
    bold: widths(0.52, 0.58, 0.48, 0.23, 0.26, 0.75, 0.52),
  },
  cairo: {
    stack: "'Cairo', 'Segoe UI', Tahoma, sans-serif",
    ascent: 1.303,
    descent: 0.571,
    figure: 0.66,
    arabic: true,
    regular: widths(0.58, 0.66, 0.53, 0.26, 0.29, 0.84, 0.55),
    bold: widths(0.6, 0.69, 0.56, 0.27, 0.31, 0.88, 0.58),
  },
};

export function fontFor(token, text) {
  return containsArabic(text) && !FONTS[token].arabic ? 'cairo' : token;
}

export function widthMm(text, font, weight, sizePt, letterSpacing = 0) {
  const table = FONTS[font][weight >= 700 ? 'bold' : 'regular'];
  let em = 0;
  for (const char of text) {
    const code = char.codePointAt(0);
    if (code === 32 || code === 160) em += table.space;
    else if (code >= 48 && code <= 57) em += table.digit;
    else if (code >= 65 && code <= 90) em += table.upper;
    else if (code >= 97 && code <= 122) em += table.lower;
    else if (ARABIC.test(char)) em += table.arabic;
    else if (code >= 0x660 && code <= 0x669) em += table.digit;
    else if (code >= 0x4e00) em += table.wide;
    else if (code < 128) em += table.punct;
    else em += table.lower;
  }
  em += (letterSpacing / 1000) * [...text].length;
  return ptToMm(em * sizePt);
}

export function wrap(text, maxWidth, measure, breakWords) {
  const lines = [];
  for (const paragraph of text.split('\n')) {
    const words = paragraph.split(/\s+/).filter(Boolean);
    if (words.length === 0) {
      lines.push('');
      continue;
    }
    let current = '';
    for (const word of words) {
      const candidate = current ? `${current} ${word}` : word;
      if (measure(candidate) <= maxWidth) {
        current = candidate;
        continue;
      }
      if (current) lines.push(current);
      current = word;
      if (!breakWords || measure(word) <= maxWidth) continue;
      let chunk = '';
      for (const char of word) {
        if (chunk && measure(chunk + char) > maxWidth) {
          lines.push(chunk);
          chunk = char;
        } else {
          chunk += char;
        }
      }
      current = chunk;
    }
    if (current) lines.push(current);
  }
  return lines.length ? lines : [''];
}

export function fitText(text, innerW, innerH, style, font, letterSpacing) {
  const measureAt = (sizePt) => (line) => widthMm(line, font, style.weight, sizePt, letterSpacing);
  const fits = (lines, sizePt) =>
    ptToMm(lines.length * sizePt * style.lineHeight) <= innerH &&
    lines.every((line) => measureAt(sizePt)(line) <= innerW + 0.01);
  const shrink = (breakWords) => {
    let sizePt = style.sizePt;
    let lines = wrap(text, innerW, measureAt(sizePt), breakWords);
    for (let step = 0; step < 200 && sizePt > 4 && !fits(lines, sizePt); step += 1) {
      sizePt = Math.max(4, sizePt * 0.96);
      lines = wrap(text, innerW, measureAt(sizePt), breakWords);
    }
    return { lines, sizePt };
  };
  if (!style.autoFit)
    return { lines: wrap(text, innerW, measureAt(style.sizePt), true), sizePt: style.sizePt };
  const whole = shrink(false);
  const tooWide = whole.lines.some((line) => measureAt(whole.sizePt)(line) > innerW + 0.01);
  return tooWide ? shrink(true) : whole;
}

export function printedCase(text, style) {
  const textCase = style.textCase ?? (style.uppercase ? 'uppercase' : 'none');
  if (textCase === 'uppercase') return text.toLocaleUpperCase();
  if (textCase === 'lowercase') return text.toLocaleLowerCase();
  if (textCase === 'titlecase') {
    return text.replace(
      /\b\p{L}[\p{L}\p{Mn}'’-]*/gu,
      (word) => word[0].toLocaleUpperCase() + word.slice(1).toLocaleLowerCase(),
    );
  }
  return text;
}

export const escapeXml = (value) =>
  String(value).replace(
    /[&<>"']/g,
    (char) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[char],
  );

export const num = (value) => Number(value.toFixed(3));

export function typeAttrs(style, font, sizePt, svg, scale = 1) {
  const decorations = [
    style.underline ? 'underline' : '',
    style.strikethrough ? 'line-through' : '',
  ].filter(Boolean);
  const stroke = style.stroke?.widthMm > 0 ? style.stroke : undefined;
  return (
    ` font-family="${escapeXml(FONTS[font].stack)}" font-size="${num(ptToMm(sizePt))}" font-weight="${style.weight}"` +
    (style.italic ? ' font-style="italic"' : '') +
    ` fill="${escapeXml(style.color)}"` +
    (decorations.length ? ` text-decoration="${decorations.join(' ')}"` : '') +
    (stroke
      ? ` stroke="${escapeXml(stroke.color)}" stroke-width="${num(stroke.widthMm * scale)}" stroke-linejoin="miter" stroke-miterlimit="4" paint-order="stroke fill"`
      : '') +
    svg.shadow(
      style.shadow && {
        ...style.shadow,
        dxMm: style.shadow.dxMm * scale,
        dyMm: style.shadow.dyMm * scale,
        blurMm: style.shadow.blurMm * scale,
      },
    )
  );
}

export function anchorFor(align, rtl, left, width) {
  if (align === 'center') return { x: left + width / 2, anchor: 'middle' };
  const atRight = align === 'right';
  return { x: atRight ? left + width : left, anchor: atRight !== rtl ? 'end' : 'start' };
}
