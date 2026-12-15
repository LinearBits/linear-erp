import type {
  Gradient,
  LabelBackground,
  LabelData,
  LabelElement,
  ProjectSettings,
  ShapeElement,
} from '../types';

export type BrandPalette = NonNullable<ProjectSettings['brandColors']>;

/** Near-black copy ink, the last resort on a fill. */
const COPY_INK = '#111827';

export const DEFAULT_BRAND_PALETTE: BrandPalette = {
  primary: '#0b57d0',
  secondary: '#172033',
  accent: '#ef4444',
};

/** `#rrggbb` moved `t` (0–1) of the way to another `#rrggbb`, per channel. */
export function hexMix(from: string, to: string, t: number): string {
  const channel = (hex: string, i: number) => parseInt(hex.slice(1 + i * 2, 3 + i * 2), 16);
  return `#${[0, 1, 2]
    .map((i) =>
      Math.round(channel(from, i) + (channel(to, i) - channel(from, i)) * t)
        .toString(16)
        .padStart(2, '0'),
    )
    .join('')}`;
}

/** A gradient stop as `#rrggbb` plus the alpha digits it carried. */
function stopParts(color: string): { hex: string; alpha: string } | null {
  const value = color.trim().toLowerCase();
  const short = /^#([0-9a-f])([0-9a-f])([0-9a-f])$/.exec(value);
  if (short) {
    const [, r, g, b] = short;
    return { hex: `#${r}${r}${g}${g}${b}${b}`, alpha: '' };
  }
  const long = /^#([0-9a-f]{6})([0-9a-f]{2})?$/.exec(value);
  return long ? { hex: `#${long[1]}`, alpha: long[2] ?? '' } : null;
}

/**
 * What a fill, or the gradient over it, puts down: each stop as `#rrggbb`
 * with the opacity its alpha digits give. A paint that draws nothing, or
 * that is not a hex colour, counts as fully clear.
 */
export function paintStops(
  fill: string,
  gradient?: Gradient,
): Array<{ hex: string; alpha: number }> {
  return (gradient ? [gradient.from, gradient.to] : [fill]).map((color) => {
    const parts = isClear(color) ? null : stopParts(color);
    if (!parts) return { hex: '#000000', alpha: 0 };
    return {
      hex: parts.hex,
      alpha: parts.alpha === '' ? 1 : Number.parseInt(parts.alpha, 16) / 255,
    };
  });
}

function brightness(hex: string): number {
  return [1, 3, 5].reduce((sum, at) => sum + Number.parseInt(hex.slice(at, at + 2), 16), 0);
}

/**
 * The gradient redrawn around a brand colour: its lighter stop takes the
 * colour and its darker stop an equally deep shade of it, so the angle, the
 * end that darkens and any stop transparency all carry over.
 */
function brandGradient(gradient: Gradient, color: string): Gradient {
  const from = stopParts(gradient.from);
  const to = stopParts(gradient.to);
  const brand = stopParts(color);
  if (!from || !to || !brand) return { ...gradient, from: color, to: color };
  const fromLevel = brightness(from.hex);
  const toLevel = brightness(to.hex);
  const light = Math.max(fromLevel, toLevel);
  const depth = light === 0 ? 0 : 1 - Math.min(fromLevel, toLevel) / light;
  const shade = hexMix(brand.hex, '#000000', depth);
  const fromIsLight = fromLevel >= toLevel;
  return {
    ...gradient,
    from: (fromIsLight ? brand.hex : shade) + from.alpha,
    to: (fromIsLight ? shade : brand.hex) + to.alpha,
  };
}

/**
 * Words that give a shape its kit colour, tried in order. Template keys and
 * English layer names carry the English words, Arabic layer names (as the
 * promo pack sets them) the Arabic ones.
 */
const SHAPE_ROLES: ReadonlyArray<readonly [keyof BrandPalette, RegExp]> = [
  ['primary', /\bclaim\b|\bseal\b|ختم/],
  [
    'accent',
    /price|discount|badge|sale|offer|burst|crescent|سعر|أسعار|خصم|خصوم|شارة|تخفيض|عرض|هلال/,
  ],
  [
    'primary',
    /call|action|\bcta\b|ribbon|head(er|line)|band|rail|banner|brand|accent|شريط|عنوان|لافتة/,
  ],
  // The promo pack paints its splashes and ornaments in its accent gold.
  [
    'accent',
    /splash|smile|wedge|fleuron|glint|divider|pill|gold|رشة|ابتسامة|مثلث (?:ال)?مائل|زخرفة|لمعة|فاصل|ذهب/,
  ],
  ['secondary', /footer|ink|base|backdrop|تذييل|قاعدة|خلفية/],
];

/** An id the editor made up: the element type, an underscore and a serial. */
const GENERATED_ID = /^[a-z]+_[0-9a-z]+$/;

/**
 * The kit colour a shape takes. A template's own key for the shape wins,
 * since a rename or a translated layer name leaves it alone; copies get new
 * ids, so their layer name decides.
 */
function shapeRole(element: ShapeElement): keyof BrandPalette | null {
  const keys = GENERATED_ID.test(element.id) ? [element.name] : [element.id, element.name];
  for (const key of keys) {
    const text = (key ?? '').toLowerCase();
    const role = SHAPE_ROLES.find(([, words]) => words.test(text));
    if (text !== '' && role) return role[0];
  }
  return null;
}

/** A paint that draws nothing, as the exports read it. */
function isClear(color: string): boolean {
  const value = color.trim().toLowerCase();
  return (
    value === '' ||
    value === 'none' ||
    value === 'transparent' ||
    /^#(?:[0-9a-f]{3}0|[0-9a-f]{6}00)$/.test(value)
  );
}

function brandElement(element: LabelElement, palette: BrandPalette): LabelElement {
  const name = (element.name ?? '').toLowerCase();
  if (element.type === 'shape') {
    const role = shapeRole(element);
    if (role === null) return element;
    const fill = palette[role];
    if (!element.gradient && isClear(element.fill)) {
      // An outline keeps its open middle; the line itself takes the colour.
      return element.stroke ? { ...element, stroke: { ...element.stroke, color: fill } } : element;
    }
    return {
      ...element,
      fill,
      ...(element.gradient ? { gradient: brandGradient(element.gradient, fill) } : {}),
      stroke: element.stroke ? { ...element.stroke, color: palette.secondary } : undefined,
    };
  }
  if (element.type === 'price') {
    const preserveLightInk = contrastRatio(element.style.color, '#000000') >= 7;
    return {
      ...element,
      style: {
        ...element.style,
        color: preserveLightInk
          ? element.style.color
          : element.field === 'oldPrice'
            ? palette.secondary
            : palette.accent,
      },
    };
  }
  if (element.type === 'text') {
    const sitsOnColour = /call to action|button|ribbon/.test(name);
    const preserveLightInk = contrastRatio(element.style.color, '#000000') >= 7;
    return {
      ...element,
      style: {
        ...element.style,
        color: sitsOnColour || preserveLightInk ? element.style.color : palette.secondary,
      },
    };
  }
  if (element.type === 'line') {
    return {
      ...element,
      stroke: { ...element.stroke, color: palette.secondary },
    };
  }
  return element;
}

/** The kit counts as set once any colour differs from the stock palette. */
export function customBrandPalette(palette: BrandPalette | undefined): BrandPalette | null {
  if (!palette) return null;
  const fields = ['primary', 'secondary', 'accent'] as const;
  return fields.every(
    (field) => palette[field].toLowerCase() === DEFAULT_BRAND_PALETTE[field].toLowerCase(),
  )
    ? null
    : palette;
}

function paintOf(element: LabelElement): string | null {
  if (element.type === 'shape') return element.fill;
  if (element.type === 'text' || element.type === 'price') {
    return element.style.color;
  }
  return null;
}

/** The colours a paint shows, as `#rrggbb`, its clear stops left out. */
function shownColours(fill: string, gradient?: Gradient): string[] {
  return paintStops(fill, gradient)
    .filter((stop) => stop.alpha > 0)
    .map((stop) => stop.hex);
}

/** How colourful a colour is: its strongest channel less its weakest. */
function chroma(hex: string): number {
  const channels = [1, 3, 5].map((at) => Number.parseInt(hex.slice(at, at + 2), 16));
  return Math.max(...channels) - Math.min(...channels);
}

/**
 * A backdrop with a stop at least this colourful is part of the artwork, as
 * on the red promos; white, cream, kraft and grey paper stay as they are.
 */
const COLOURED_BACKDROP = 64;

/** Colours no more than this far apart on any channel read as one. */
const SAME_COLOUR = 16;

function sameColour(a: string, b: string): boolean {
  return [1, 3, 5].every(
    (at) =>
      Math.abs(
        Number.parseInt(a.slice(at, at + 2), 16) - Number.parseInt(b.slice(at, at + 2), 16),
      ) <= SAME_COLOUR,
  );
}

/**
 * The kit colour a coloured backdrop takes. It stays one with recoloured
 * artwork painted in its own colour, like a band melted into it; otherwise
 * it takes the first of primary, offer and ink that no recoloured shape
 * took, so the artwork on it stays visible.
 */
function backdropColour(
  data: LabelData,
  branded: readonly LabelElement[],
  palette: BrandPalette,
): string {
  const backdrop = shownColours(data.background.fill, data.background.gradient);
  const taken = new Set<string>();
  for (const [index, element] of data.elements.entries()) {
    const after = branded[index];
    if (element.type !== 'shape' || element.hidden) continue;
    if (after === element || after!.type !== 'shape') continue;
    const before = shownColours(element.fill, element.gradient);
    const melted =
      before.length > 0 &&
      before.every((colour) => backdrop.some((paper) => sameColour(colour, paper)));
    if (melted) return after!.fill;
    taken.add(after!.fill.toLowerCase());
  }
  return (
    [palette.primary, palette.accent, palette.secondary].find(
      (colour) => !taken.has(colour.toLowerCase()),
    ) ?? palette.primary
  );
}

/**
 * A coloured backdrop, flat or graded, redrawn around its kit colour with
 * the same shading as the artwork; paper-coloured ones are left alone.
 */
function brandBackdrop(
  data: LabelData,
  branded: readonly LabelElement[],
  palette: BrandPalette,
): LabelBackground {
  const { background } = data;
  const colours = shownColours(background.fill, background.gradient);
  if (!colours.some((colour) => chroma(colour) >= COLOURED_BACKDROP)) {
    return background;
  }
  const fill = backdropColour(data, branded, palette);
  return background.gradient
    ? {
        ...background,
        fill,
        gradient: brandGradient(background.gradient, fill),
      }
    : { ...background, fill };
}

/** The hue of a colour in degrees; 0 for a grey. */
function hue(hex: string): number {
  const [r, g, b] = [1, 3, 5].map((at) => Number.parseInt(hex.slice(at, at + 2), 16));
  const high = Math.max(r!, g!, b!);
  const span = high - Math.min(r!, g!, b!);
  if (span === 0) return 0;
  const sector =
    high === r
      ? ((g! - b!) / span + 6) % 6
      : high === g
        ? (b! - r!) / span + 2
        : (r! - g!) / span + 4;
  return sector * 60;
}

/** Colours this close in hue, and colourful, are shades of one another. */
const SAME_HUE_DEGREES = 12;

function shadeOf(colour: string, of: string): boolean {
  const apart = Math.abs(hue(colour) - hue(of));
  return (
    chroma(colour) >= COLOURED_BACKDROP / 2 && Math.min(apart, 360 - apart) <= SAME_HUE_DEGREES
  );
}

/**
 * Shapes the kit leaves alone but that are painted in shades of the backdrop,
 * like a deeper panel or a soft glow, take the same shades of its new colour:
 * as much darker, or lighter, than it as they were.
 */
function shadeWithBackdrop(
  data: LabelData,
  branded: readonly LabelElement[],
  fill: string,
): LabelElement[] {
  const backdrop = shownColours(data.background.fill, data.background.gradient);
  const light = backdrop.reduce((a, b) => (brightness(b) > brightness(a) ? b : a));
  const shade = (colour: string): string => {
    const parts = stopParts(colour);
    if (!parts || !shadeOf(parts.hex, light)) return colour;
    const level = brightness(parts.hex) / brightness(light);
    const moved =
      level <= 1
        ? hexMix(fill, '#000000', 1 - level)
        : hexMix(
            fill,
            '#ffffff',
            (brightness(parts.hex) - brightness(light)) / (765 - brightness(light)),
          );
    return moved + parts.alpha;
  };
  return branded.map((after, index) => {
    const element = data.elements[index];
    if (after !== element || element.type !== 'shape' || element.hidden) {
      return after;
    }
    const colours = shownColours(element.fill, element.gradient);
    if (colours.length === 0 || !colours.every((colour) => shadeOf(colour, light))) {
      return element;
    }
    return {
      ...element,
      fill: shade(element.fill),
      ...(element.gradient
        ? {
            gradient: {
              ...element.gradient,
              from: shade(element.gradient.from),
              to: shade(element.gradient.to),
            },
          }
        : {}),
    };
  });
}

/**
 * A label border that shared its colour with the recoloured backdrop or
 * artwork moves with it: the backdrop decides first, then the first such
 * shape, then the first such text, then a price.
 */
function brandBorder(
  data: LabelData,
  branded: readonly LabelElement[],
  background: LabelBackground,
): LabelBackground {
  const border = data.background.borderColor?.toLowerCase();
  if (!border) return background;
  const [borderColour] = shownColours(border);
  if (
    background !== data.background &&
    borderColour !== undefined &&
    shownColours(data.background.fill, data.background.gradient).includes(borderColour)
  ) {
    return { ...background, borderColor: background.fill };
  }
  for (const type of ['shape', 'text', 'price'] as const) {
    for (const [index, element] of data.elements.entries()) {
      if (element.type !== type) continue;
      const after = paintOf(branded[index]!);
      if (
        paintOf(element)?.toLowerCase() === border &&
        after !== null &&
        after.toLowerCase() !== border
      ) {
        return { ...background, borderColor: after };
      }
    }
  }
  return background;
}

/**
 * What element `index` now sits on, when Apply colours changed it: the new
 * fill of the topmost shape under its middle, or the backdrop's new colours
 * when no shape is there. Null when it sits on anything left as it was.
 */
function recolouredFillUnder(
  source: readonly LabelElement[],
  branded: readonly LabelElement[],
  index: number,
  backdrop: readonly string[] | null,
): readonly string[] | null {
  const { frame } = source[index]!;
  const x = frame.xMm + frame.wMm / 2;
  const y = frame.yMm + frame.hMm / 2;
  for (let below = index - 1; below >= 0; below -= 1) {
    const shape = source[below];
    if (shape!.type !== 'shape' || shape!.hidden) continue;
    const { xMm, yMm, wMm, hMm } = shape!.frame;
    if (x < xMm || x > xMm + wMm || y < yMm || y > yMm + hMm) continue;
    const after = branded[below];
    return after !== shape && after!.type === 'shape' ? [after!.fill] : null;
  }
  return backdrop;
}

export function applyBrandPalette(data: LabelData, palette: BrandPalette): LabelData {
  const brandedShapes = data.elements.map((element) => brandElement(element, palette));
  const background = brandBackdrop(data, brandedShapes, palette);
  const recoloured = background !== data.background;
  const branded = recoloured
    ? shadeWithBackdrop(data, brandedShapes, background.fill)
    : brandedShapes;
  const backdrop = recoloured ? shownColours(background.fill, background.gradient) : null;
  // Copy on a recoloured panel, burst, ribbon or backdrop keeps its colour
  // while that still reads on the new fill (prices print large: 3:1), else
  // takes the kit ink that reads best there.
  const elements = branded.map((element, index): LabelElement => {
    const source = data.elements[index];
    if (source!.type !== 'text' && source!.type !== 'price') return element;
    // Copy with its own highlight reads on that, not on the shape below.
    if (source!.background) return element;
    const fills = recolouredFillUnder(data.elements, branded, index, backdrop);
    if (fills === null) return element;
    const floor = source!.type === 'price' ? 3 : 4.5;
    const color = fills.every((fill) => contrastRatio(source!.style.color, fill) >= floor)
      ? source!.style.color
      : inkOn(fills, ['#ffffff', palette.secondary, COPY_INK]);
    if (element.type === 'price') {
      return { ...element, style: { ...element.style, color } };
    }
    if (element.type === 'text') {
      return { ...element, style: { ...element.style, color } };
    }
    return element;
  });
  return {
    ...data,
    background: brandBorder(data, elements, background),
    elements,
  };
}

/**
 * The candidate that reads best on the fill, preferring the first that passes
 * AA. Given several fills, as copy spanning a gradient or two surfaces, it
 * must pass on every one, and the fallback is the best on the worst of them.
 */
export function inkOn(fill: string | readonly string[], candidates: readonly string[]): string {
  const fills = typeof fill === 'string' ? [fill] : fill;
  const worst = (ink: string) => Math.min(...fills.map((surface) => contrastRatio(ink, surface)));
  const passing = candidates.find((candidate) => worst(candidate) >= 4.5);
  if (passing) return passing;
  return [...candidates].sort((a, b) => worst(b) - worst(a))[0]!;
}

export function contrastRatio(foreground: string, background: string): number {
  const channel = (hex: string, offset: number) => {
    const value = Number.parseInt(hex.slice(offset, offset + 2), 16) / 255;
    return value <= 0.03928 ? value / 12.92 : ((value + 0.055) / 1.055) ** 2.4;
  };
  const normalize = (value: string) => {
    const short = /^#[0-9a-f]{3}$/i.test(value)
      ? `#${value[1]}${value[1]}${value[2]}${value[2]}${value[3]}${value[3]}`
      : value;
    if (!/^#[0-9a-f]{6}$/i.test(short)) return 0;
    return 0.2126 * channel(short, 1) + 0.7152 * channel(short, 3) + 0.0722 * channel(short, 5);
  };
  const a = normalize(foreground);
  const b = normalize(background);
  const lighter = Math.max(a, b);
  const darker = Math.min(a, b);
  return (lighter + 0.05) / (darker + 0.05);
}
