import type { TemplateBuildResult, TemplateSizeContext, TemplateTheme } from '../types.js';
import {
  box,
  burstFactory,
  makePt,
  photoFactory,
  priceFactory,
  rel,
  ruleFactory,
  shape,
  textFactory,
  wasStyle,
} from '../elements.js';

export const pt = makePt(6);

export const text = textFactory({ pt });

export const price = priceFactory({ pt, ratio: 0.76 });

export const burst = burstFactory(14);

export const photo = photoFactory({
  fit: 'cover',
  radiusMm: 2,
  name: 'Garment photo',
});

export const rule = ruleFactory(0.35);

export interface BuildProps {
  idx: number;
  tagline: string;
  subline: string;
  badge: string;
}

export function buildHeroLeftPhoto(
  size: TemplateSizeContext,
  t: TemplateTheme,
  meta: BuildProps,
): TemplateBuildResult {
  const isWide = size.widthMm >= size.heightMm;
  const col = meta.idx % 10;
  const row = Math.floor(meta.idx / 10);
  const px = 0.01 + col * 0.01;
  const py = 0.01 + row * 0.01;

  if (isWide) {
    const pw = 0.23;
    const bx = px + pw + 0.02;
    const bw = 0.16;
    return {
      background: {
        fill: t.paper,
        borderColor: t.muted,
        borderWidthMm: 0.3,
        radiusMm: 2,
      },
      elements: [
        photo('photo', rel(size, px, py, pw, 0.84), 'cover', 2),
        shape('badge-bg', rel(size, bx, py, bw, 0.12), t.accent, 'rect', {
          radiusMm: 3,
        }),
        text('badge-txt', rel(size, bx + 0.01, py + 0.01, bw - 0.02, 0.1), meta.badge, {
          color: t.accentInk,
          weight: 700,
          align: 'center',
          uppercase: true,
          fontToken: 'archivo',
        }),
        text('tagline', rel(size, bx, py + 0.14, 0.94 - bx, 0.12), meta.tagline, {
          color: t.muted,
          weight: 700,
          letterSpacing: 150,
          uppercase: true,
          fontToken: 'oswald',
        }),
        text('name', rel(size, bx, py + 0.28, 0.94 - bx, 0.18), '{name}', {
          color: t.ink,
          weight: 700,
          fontToken: 'archivo',
        }),
        price('price', rel(size, bx, py + 0.48, 0.22, 0.18), 'price', {
          color: t.accent,
          weight: 700,
          fontToken: 'archivo',
        }),
        price(
          'old-price',
          rel(size, bx + 0.24, py + 0.5, 0.15, 0.15),
          'oldPrice',
          wasStyle(t, 'left'),
        ),
        text('sizes', rel(size, bx, 0.88, 0.94 - bx, 0.06), '{sizes}', {
          color: t.muted,
          sizePt: pt(size.heightMm * 0.05),
        }),
      ],
    };
  } else {
    return {
      background: {
        fill: t.paper,
        borderColor: t.muted,
        borderWidthMm: 0.3,
        radiusMm: 2,
      },
      elements: [
        photo('photo', rel(size, px, py, 0.92 - px, 0.3), 'cover', 2),
        shape('badge-bg', rel(size, 0.06, py + 0.02, 0.34, 0.06), t.accent, 'rect', {
          radiusMm: 3,
        }),
        text('badge-txt', rel(size, 0.07, py + 0.03, 0.32, 0.04), meta.badge, {
          color: t.accentInk,
          weight: 700,
          align: 'center',
          uppercase: true,
          fontToken: 'archivo',
        }),
        text('tagline', rel(size, 0.06, py + 0.32, 0.88, 0.05), meta.tagline, {
          color: t.muted,
          weight: 700,
          letterSpacing: 140,
          uppercase: true,
          fontToken: 'oswald',
        }),
        text('name', rel(size, 0.06, py + 0.38, 0.88, 0.09), '{name}', {
          color: t.ink,
          weight: 700,
          fontToken: 'archivo',
        }),
        text('subline', rel(size, 0.06, py + 0.48, 0.88, 0.05), meta.subline, {
          color: t.muted,
          uppercase: true,
        }),
        rule('sep', rel(size, 0.06, py + 0.54, 0.88, 0.003), t.muted),
        price('price', rel(size, 0.06, py + 0.56, 0.44, 0.11), 'price', {
          color: t.accent,
          weight: 700,
          fontToken: 'archivo',
        }),
        price('old-price', rel(size, 0.52, py + 0.58, 0.4, 0.08), 'oldPrice', wasStyle(t, 'left')),
        text('sizes', rel(size, 0.06, 0.88, 0.88, 0.06), '{sizes}', {
          color: t.muted,
          sizePt: pt(size.heightMm * 0.025),
        }),
      ],
    };
  }
}

export function buildHeroRightPhoto(
  size: TemplateSizeContext,
  t: TemplateTheme,
  meta: BuildProps,
): TemplateBuildResult {
  const isWide = size.widthMm >= size.heightMm;
  const col = meta.idx % 10;
  const row = Math.floor(meta.idx / 10);
  const px = 0.01 + col * 0.01;
  const py = 0.01 + row * 0.01;

  if (isWide) {
    const pw = 0.23;
    const photoX = 0.94 - pw - px;
    return {
      background: {
        fill: t.paper,
        borderColor: t.muted,
        borderWidthMm: 0.3,
        radiusMm: 2,
      },
      elements: [
        photo('photo', rel(size, photoX, py, pw, 0.84), 'cover', 2),
        shape('badge-bg', rel(size, 0.03 + px, py, 0.16, 0.12), t.accent, 'rect', { radiusMm: 3 }),
        text('badge-txt', rel(size, 0.04 + px, py + 0.01, 0.14, 0.1), meta.badge, {
          color: t.accentInk,
          weight: 700,
          align: 'center',
          uppercase: true,
          fontToken: 'archivo',
        }),
        text('tagline', rel(size, 0.03 + px, py + 0.14, photoX - 0.05 - px, 0.12), meta.tagline, {
          color: t.muted,
          weight: 700,
          letterSpacing: 150,
          uppercase: true,
          fontToken: 'oswald',
        }),
        text('name', rel(size, 0.03 + px, py + 0.28, photoX - 0.05 - px, 0.18), '{name}', {
          color: t.ink,
          weight: 700,
          fontToken: 'archivo',
        }),
        price('price', rel(size, 0.03 + px, py + 0.48, 0.22, 0.18), 'price', {
          color: t.accent,
          weight: 700,
          fontToken: 'archivo',
        }),
        price(
          'old-price',
          rel(size, 0.26 + px, py + 0.5, 0.15, 0.15),
          'oldPrice',
          wasStyle(t, 'left'),
        ),
        text('sizes', rel(size, 0.03 + px, 0.88, photoX - 0.05 - px, 0.06), '{sizes}', {
          color: t.muted,
          sizePt: pt(size.heightMm * 0.05),
        }),
      ],
    };
  } else {
    return {
      background: {
        fill: t.paper,
        borderColor: t.muted,
        borderWidthMm: 0.3,
        radiusMm: 2,
      },
      elements: [
        photo('photo', rel(size, px, 0.32 + py, 0.92 - px, 0.3), 'cover', 2),
        shape('badge-bg', rel(size, 0.06, py + 0.02, 0.34, 0.06), t.accent, 'rect', {
          radiusMm: 3,
        }),
        text('badge-txt', rel(size, 0.07, py + 0.03, 0.32, 0.04), meta.badge, {
          color: t.accentInk,
          weight: 700,
          align: 'center',
          uppercase: true,
          fontToken: 'archivo',
        }),
        text('tagline', rel(size, 0.06, 0.1 + py, 0.88, 0.05), meta.tagline, {
          color: t.muted,
          weight: 700,
          letterSpacing: 140,
          uppercase: true,
          fontToken: 'oswald',
        }),
        text('name', rel(size, 0.06, 0.16 + py, 0.88, 0.09), '{name}', {
          color: t.ink,
          weight: 700,
          fontToken: 'archivo',
        }),
        price('price', rel(size, 0.06, 0.64 + py, 0.44, 0.11), 'price', {
          color: t.accent,
          weight: 700,
          fontToken: 'archivo',
        }),
        price('old-price', rel(size, 0.52, 0.66 + py, 0.4, 0.08), 'oldPrice', wasStyle(t, 'left')),
        text('sizes', rel(size, 0.06, 0.88, 0.88, 0.06), '{sizes}', {
          color: t.muted,
          sizePt: pt(size.heightMm * 0.025),
        }),
      ],
    };
  }
}

export function buildSplitBadge(
  size: TemplateSizeContext,
  t: TemplateTheme,
  meta: BuildProps,
): TemplateBuildResult {
  const isWide = size.widthMm >= size.heightMm;
  const col = meta.idx % 10;
  const row = Math.floor(meta.idx / 10);
  const px = 0.01 + col * 0.01;
  const py = 0.01 + row * 0.01;
  const pw = 0.22;
  const pts = 10 + (meta.idx % 6) * 2;
  const contentX = px + pw + 0.18;

  return {
    background: {
      fill: t.paper,
      borderColor: t.muted,
      borderWidthMm: 0.3,
      radiusMm: 2,
    },
    elements: [
      photo(
        'photo',
        isWide ? rel(size, px, py, pw, 0.84) : rel(size, px, py, 0.92 - px, 0.3),
        'cover',
        2,
      ),
      burst(
        'burst',
        isWide
          ? rel(size, px + pw + 0.02, py + 0.02, 0.14, 0.36)
          : rel(size, 0.64, py + 0.02, 0.24, 0.16),
        t.accent,
        pts,
      ),
      text(
        'burst-txt',
        isWide
          ? rel(size, px + pw + 0.03, py + 0.13, 0.12, 0.14)
          : rel(size, 0.66, py + 0.06, 0.2, 0.08),
        meta.badge,
        {
          color: t.accentInk,
          weight: 700,
          align: 'center',
          uppercase: true,
          fontToken: 'archivo',
        },
      ),
      text(
        'tagline',
        isWide
          ? rel(size, contentX, 0.06 + py, 0.94 - contentX, 0.13)
          : rel(size, 0.06, py + 0.32, 0.88, 0.05),
        meta.tagline,
        {
          color: t.muted,
          weight: 700,
          letterSpacing: 140,
          uppercase: true,
          fontToken: 'oswald',
        },
      ),
      text(
        'name',
        isWide
          ? rel(size, contentX, 0.21 + py, 0.94 - contentX, 0.18)
          : rel(size, 0.06, py + 0.38, 0.88, 0.09),
        '{name}',
        { color: t.ink, weight: 700, fontToken: 'archivo' },
      ),
      text(
        'subline',
        isWide
          ? rel(size, contentX, 0.41 + py, 0.94 - contentX, 0.09)
          : rel(size, 0.06, py + 0.48, 0.88, 0.05),
        meta.subline,
        { color: t.muted, uppercase: true },
      ),
      price(
        'price',
        isWide ? rel(size, contentX, 0.52 + py, 0.2, 0.18) : rel(size, 0.06, py + 0.55, 0.44, 0.11),
        'price',
        { color: t.accent, weight: 700, fontToken: 'archivo' },
      ),
      price(
        'old-price',
        isWide
          ? rel(size, contentX + 0.22, 0.54 + py, 0.14, 0.14)
          : rel(size, 0.52, py + 0.57, 0.4, 0.08),
        'oldPrice',
        wasStyle(t, 'left'),
      ),
      text(
        'sizes',
        isWide
          ? rel(size, contentX, 0.88, 0.94 - contentX, 0.06)
          : rel(size, 0.06, 0.88, 0.88, 0.06),
        '{sizes}',
        { color: t.muted, sizePt: pt(size.heightMm * (isWide ? 0.05 : 0.025)) },
      ),
    ],
  };
}

export function buildEditorialCenter(
  size: TemplateSizeContext,
  t: TemplateTheme,
  meta: BuildProps,
): TemplateBuildResult {
  const isWide = size.widthMm >= size.heightMm;
  const col = meta.idx % 10;
  const row = Math.floor(meta.idx / 10);
  const px = 0.01 + col * 0.01;
  const py = 0.01 + row * 0.01;

  if (isWide) {
    const pw = 0.22;
    const bx = px + pw + 0.05;
    return {
      background: {
        fill: t.paper,
        borderColor: t.muted,
        borderWidthMm: 0.3,
        radiusMm: 0,
      },
      elements: [
        photo('photo', rel(size, px, py + 0.02, pw, 0.8), 'cover', 0),
        rule('line-left', rel(size, px + pw + 0.02, 0.06, 0.002, 0.8), t.muted),
        text('brand', rel(size, bx, py + 0.02, 0.94 - bx, 0.12), '{brand}', {
          color: t.accent,
          weight: 700,
          letterSpacing: 180,
          uppercase: true,
          fontToken: 'oswald',
        }),
        text('name', rel(size, bx, py + 0.16, 0.94 - bx, 0.19), '{name}', {
          color: t.ink,
          weight: 700,
          fontToken: 'archivo',
        }),
        text('subline', rel(size, bx, py + 0.37, 0.94 - bx, 0.09), meta.subline, {
          color: t.muted,
          letterSpacing: 70,
          uppercase: true,
        }),
        price('price', rel(size, bx, py + 0.48, 0.22, 0.18), 'price', {
          color: t.ink,
          weight: 700,
          fontToken: 'oswald',
        }),
        price(
          'old-price',
          rel(size, bx + 0.24, py + 0.5, 0.15, 0.14),
          'oldPrice',
          wasStyle(t, 'left'),
        ),
        text('badge-box', rel(size, bx, 0.88, 0.94 - bx, 0.06), meta.badge, {
          color: t.muted,
          letterSpacing: 100,
          uppercase: true,
        }),
      ],
    };
  } else {
    return {
      background: {
        fill: t.paper,
        borderColor: t.muted,
        borderWidthMm: 0.3,
        radiusMm: 0,
      },
      elements: [
        text('brand', rel(size, 0.08, py + 0.02, 0.84, 0.05), '{brand}', {
          color: t.accent,
          weight: 700,
          align: 'center',
          letterSpacing: 200,
          uppercase: true,
          fontToken: 'oswald',
        }),
        rule('top-rule', rel(size, 0.25, py + 0.08, 0.5, 0.002), t.muted),
        photo('photo', rel(size, px, py + 0.1, 0.92 - px, 0.3), 'cover', 0),
        text('name', rel(size, 0.08, py + 0.42, 0.84, 0.09), '{name}', {
          color: t.ink,
          weight: 700,
          align: 'center',
          fontToken: 'archivo',
        }),
        text('subline', rel(size, 0.08, py + 0.52, 0.84, 0.04), meta.subline, {
          color: t.muted,
          align: 'center',
          letterSpacing: 90,
          uppercase: true,
        }),
        rule('mid-rule', rel(size, 0.15, py + 0.57, 0.7, 0.002), t.muted),
        price('price', rel(size, 0.15, py + 0.59, 0.36, 0.11), 'price', {
          color: t.ink,
          weight: 700,
          align: 'right',
          fontToken: 'oswald',
        }),
        price('old-price', rel(size, 0.53, py + 0.61, 0.35, 0.08), 'oldPrice', wasStyle(t, 'left')),
        text('sizes', rel(size, 0.08, 0.88, 0.84, 0.06), '{sizes}', {
          color: t.muted,
          align: 'center',
          sizePt: pt(size.heightMm * 0.022),
        }),
      ],
    };
  }
}

export function buildLoudClearance(
  size: TemplateSizeContext,
  t: TemplateTheme,
  meta: BuildProps,
): TemplateBuildResult {
  const isWide = size.widthMm >= size.heightMm;
  const col = meta.idx % 10;
  const row = Math.floor(meta.idx / 10);
  const px = 0.01 + col * 0.01;
  const py = 0.01 + row * 0.01;
  const pw = 0.22;
  const pts = 12 + (meta.idx % 6) * 2;
  const colX = px + pw + 0.03;
  const contentX = colX + 0.16;

  return {
    background: { fill: t.accent, radiusMm: 2 },
    elements: [
      box('top-bar', rel(size, 0, 0, 1, isWide ? 0.2 : 0.11), t.ink),
      text('headline', rel(size, 0.04, 0.02, 0.92, isWide ? 0.16 : 0.07), meta.tagline, {
        color: t.accent,
        weight: 700,
        align: 'center',
        letterSpacing: 170,
        uppercase: true,
        fontToken: 'archivo',
      }),
      photo(
        'photo',
        isWide ? rel(size, px, 0.24 + py, pw, 0.58) : rel(size, px, 0.13 + py, 0.88, 0.3),
        'cover',
        2,
      ),
      burst(
        'burst',
        isWide ? rel(size, colX, 0.24 + py, 0.14, 0.42) : rel(size, 0.64, 0.14 + py, 0.24, 0.16),
        t.paper,
        pts,
      ),
      text(
        'burst-txt',
        isWide
          ? rel(size, colX + 0.01, 0.36 + py, 0.12, 0.16)
          : rel(size, 0.66, 0.18 + py, 0.2, 0.08),
        meta.badge,
        {
          color: t.accent,
          weight: 700,
          align: 'center',
          uppercase: true,
          fontToken: 'archivo',
        },
      ),
      text(
        'name',
        isWide
          ? rel(size, contentX, 0.24 + py, 0.94 - contentX, 0.18)
          : rel(size, 0.06, 0.45 + py, 0.88, 0.09),
        '{name}',
        { color: t.accentInk, weight: 700, fontToken: 'archivo' },
      ),
      price(
        'price',
        isWide ? rel(size, contentX, 0.44 + py, 0.21, 0.2) : rel(size, 0.06, 0.56 + py, 0.44, 0.12),
        'price',
        { color: t.accentInk, weight: 700, fontToken: 'archivo' },
      ),
      price(
        'old-price',
        isWide
          ? rel(size, contentX + 0.22, 0.47 + py, 0.14, 0.15)
          : rel(size, 0.52, 0.59 + py, 0.4, 0.08),
        'oldPrice',
        wasStyle(t, 'left', { color: t.accentInk }),
      ),
      text(
        'subline',
        isWide
          ? rel(size, contentX, 0.88, 0.94 - contentX, 0.06)
          : rel(size, 0.06, 0.88, 0.88, 0.06),
        meta.subline,
        { color: t.accentInk, uppercase: true },
      ),
    ],
  };
}

export function buildActiveSpeed(
  size: TemplateSizeContext,
  t: TemplateTheme,
  meta: BuildProps,
): TemplateBuildResult {
  const isWide = size.widthMm >= size.heightMm;
  const col = meta.idx % 10;
  const row = Math.floor(meta.idx / 10);
  const px = 0.01 + col * 0.01;
  const py = 0.01 + row * 0.01;
  const pw = 0.22;
  const bx = 0.05 + px + pw + 0.03;

  return {
    background: {
      fill: t.paper,
      borderColor: t.accent,
      borderWidthMm: 0.6,
      radiusMm: 1,
    },
    elements: [
      shape(
        'speed-stripe',
        rel(size, 0, 0, isWide ? 0.03 : 1, isWide ? 1 : 0.03),
        t.accent,
        'rect',
      ),
      photo(
        'photo',
        isWide
          ? rel(size, 0.05 + px, 0.04 + py, pw, 0.8)
          : rel(size, 0.05 + px, 0.05 + py, 0.88 - px, 0.3),
        'cover',
        1,
      ),
      shape(
        'badge-box',
        isWide ? rel(size, bx, 0.04 + py, 0.18, 0.11) : rel(size, 0.08, 0.37 + py, 0.32, 0.05),
        t.accent,
        'rect',
      ),
      text(
        'badge-txt',
        isWide
          ? rel(size, bx + 0.01, 0.05 + py, 0.16, 0.09)
          : rel(size, 0.09, 0.38 + py, 0.3, 0.03),
        meta.badge,
        {
          color: t.accentInk,
          weight: 700,
          align: 'center',
          uppercase: true,
          fontToken: 'archivo',
        },
      ),
      text(
        'tagline',
        isWide ? rel(size, bx, 0.17 + py, 0.94 - bx, 0.13) : rel(size, 0.08, 0.44 + py, 0.84, 0.05),
        meta.tagline,
        {
          color: t.muted,
          weight: 700,
          letterSpacing: 140,
          uppercase: true,
          fontToken: 'oswald',
        },
      ),
      text(
        'name',
        isWide ? rel(size, bx, 0.32 + py, 0.94 - bx, 0.18) : rel(size, 0.08, 0.51 + py, 0.84, 0.09),
        '{name}',
        { color: t.ink, weight: 700, fontToken: 'archivo' },
      ),
      price(
        'price',
        isWide ? rel(size, bx, 0.52 + py, 0.23, 0.2) : rel(size, 0.08, 0.62 + py, 0.44, 0.11),
        'price',
        { color: t.accent, weight: 700, fontToken: 'archivo' },
      ),
      price(
        'old-price',
        isWide
          ? rel(size, bx + 0.25, 0.55 + py, 0.15, 0.15)
          : rel(size, 0.54, 0.65 + py, 0.36, 0.08),
        'oldPrice',
        wasStyle(t, 'left'),
      ),
      text(
        'sizes',
        isWide ? rel(size, bx, 0.88, 0.94 - bx, 0.06) : rel(size, 0.08, 0.88, 0.84, 0.06),
        '{sizes}',
        { color: t.muted, sizePt: pt(size.heightMm * (isWide ? 0.05 : 0.022)) },
      ),
    ],
  };
}

export function buildLayout(
  layout: string,
  size: TemplateSizeContext,
  t: TemplateTheme,
  meta: BuildProps,
): TemplateBuildResult {
  switch (layout) {
    case 'hero-left-photo':
      return buildHeroLeftPhoto(size, t, meta);
    case 'hero-right-photo':
      return buildHeroRightPhoto(size, t, meta);
    case 'split-badge-right':
      return buildSplitBadge(size, t, meta);
    case 'editorial-center':
    case 'tailor-heritage':
    case 'cozy-lookbook':
    case 'luxury-gold':
    case 'delicate-lounge':
    case 'boho-flow':
      return buildEditorialCenter(size, t, meta);
    case 'loud-clearance':
    case 'black-friday-burst':
    case 'retro-colorblock':
      return buildLoudClearance(size, t, meta);
    case 'active-speed':
    case 'sneaker-box':
    case 'bold-sale-strip':
    case 'heritage-grid':
    case 'playful-badge':
    default:
      return buildActiveSpeed(size, t, meta);
  }
}
