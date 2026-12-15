import type { LabelTemplate } from '../types.js';
import { artboard, backdrop, latinText, photo, path, theme } from './kit.js';

const STAR_YELLOW = theme('star-yellow', 'Star Yellow', {
  accent: '#ffcc00',
  accentInk: '#000000',
  ink: '#000000',
  muted: '#d32f2f',
  paper: '#ffffff',
});

const STAR_RED = theme('star-red', 'Star Red', {
  accent: '#ff0000',
  accentInk: '#ffffff',
  ink: '#000000',
  muted: '#000000',
  paper: '#ffff00',
});

const STAR_VERTICES = [
  { x: 0.5, y: 0.0 },
  { x: 0.6, y: 0.35 },
  { x: 1.0, y: 0.35 },
  { x: 0.68, y: 0.57 },
  { x: 0.79, y: 0.95 },
  { x: 0.5, y: 0.75 },
  { x: 0.21, y: 0.95 },
  { x: 0.32, y: 0.57 },
  { x: 0.0, y: 0.35 },
  { x: 0.4, y: 0.35 },
];

export const PROMO_STAR_EXPLOSION: LabelTemplate = {
  id: 'promo-star-explosion',
  name: 'Star Explosion',
  category: 'ads',
  description: 'A dynamic promo template featuring a custom SVG star and prominent product photo.',
  bestFor: 'Highlighting special offers and explosive deals.',
  tags: ['promo', 'star', 'explosion', 'photo', 'svg', 'sale'],
  defaultSizeId: 'social-4x5',
  suitedSizes: ['sign', 'social', 'custom'],
  themes: [STAR_YELLOW, STAR_RED],
  build(size, t) {
    const ab = artboard(size, 1000, 1000);
    return {
      background: backdrop(t.paper),
      elements: [
        photo(ab, 'main-photo', [0, 0, 1000, 600]),
        path(ab, 'star-shape', [50, 50, 400, 400], STAR_VERTICES, {
          fill: t.accent,
        }),
        latinText(ab, 'star-text', { cx: 250, cy: 260, w: 300, h: 200 }, 'WOW!', {
          font: 'archivo',
          fontPx: 120,
          color: t.accentInk,
          align: 'center',
          weight: 700,
        }),
        latinText(ab, 'name', { cx: 500, cy: 750, w: 900, h: 100 }, '{name}', {
          font: 'archivo',
          fontPx: 90,
          color: t.ink,
          align: 'center',
          weight: 700,
        }),
        latinText(ab, 'offer', { cx: 500, cy: 880, w: 900, h: 100 }, '{pctOff}% OFF', {
          font: 'oswald',
          fontPx: 110,
          color: t.muted,
          align: 'center',
          weight: 700,
        }),
      ],
    };
  },
};
