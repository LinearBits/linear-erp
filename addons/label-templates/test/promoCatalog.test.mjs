import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import {
  ARABIC_TEMPLATES,
  PROMO_TEMPLATES,
  TEMPLATES,
  defaultSize,
  getTemplate,
} from '../dist/index.js';
import { PHOTO_NAME, isArabicCopy } from '../dist/promo/kit.js';
import {
  above,
  ARABIC,
  assertDurableShape,
  atLeast,
  atMost,
  includes,
  itEach,
} from './helpers.mjs';

const EXPECTED = [
  {
    id: 'promo-slanted-percent',
    category: 'sale',
    size: 'social-1x1',
    suited: ['social', 'custom'],
  },
  {
    id: 'promo-discount-message',
    category: 'sale',
    size: 'banner-3x1',
    suited: ['social', 'custom'],
  },
  {
    id: 'promo-broken-prices',
    category: 'bold',
    size: 'social-1x1',
    suited: ['social', 'custom'],
  },
  {
    id: 'promo-wholesale-gold',
    category: 'ads',
    size: 'social-4x5',
    suited: ['social', 'sign', 'custom'],
  },
  {
    id: 'promo-giant-discount',
    category: 'sale',
    size: 'banner-5x2',
    suited: ['social', 'custom'],
  },
  {
    id: 'promo-discount-smile',
    category: 'sale',
    size: 'story-9x16',
    suited: ['social', 'custom'],
  },
  {
    id: 'promo-discount-leaderboard',
    category: 'sale',
    size: 'leaderboard-5x1',
    suited: ['social', 'custom'],
  },
  {
    id: 'promo-discount-tower',
    category: 'sale',
    size: 'skyscraper-1x5',
    suited: ['social', 'custom'],
  },
  {
    id: 'sale-band-banner',
    category: 'sale',
    size: 'banner-3x1',
    suited: ['social', 'custom'],
  },
  {
    id: 'promo-spice-split',
    category: 'ads',
    size: 'social-4x5',
    suited: ['social', 'sign', 'custom'],
  },
  {
    id: 'promo-star-explosion',
    category: 'ads',
    size: 'social-4x5',
    suited: ['sign', 'social', 'custom'],
  },
];

/** The templates that seed a sample product. */
const SEEDED = new Set([
  'promo-discount-smile',
  'promo-discount-leaderboard',
  'promo-discount-tower',
  'promo-spice-split',
]);

/** Arabic that hugs a gap from its left edge: `templateId/elementId`. */
const ARABIC_LEFT_ALIGNED = new Set(['promo-discount-leaderboard/discount']);

const CUSTOM_ARTBOARDS = [
  { artboard: 'narrow', widthMm: 90, heightMm: 160 },
  { artboard: 'wide', widthMm: 320, heightMm: 90 },
];

function expectBounded(elements, size) {
  assert.equal(new Set(elements.map((element) => element.id)).size, elements.length);
  for (const element of elements) {
    const { xMm, yMm, wMm, hMm } = element.frame;
    const where = `${element.id} ${JSON.stringify(element.frame)}`;
    atLeast(xMm, 0, where);
    atLeast(yMm, 0, where);
    atMost(xMm + wMm, size.widthMm, where);
    atMost(yMm + hMm, size.heightMm, where);
  }
}

/**
 * Loading a project or saved template repairs shapes; a template's own
 * shapes must come back unchanged (a path with under 3 or over 512 vertices
 * would not).
 */
function expectDurableShapes(elements) {
  for (const element of elements) assertDurableShape(element);
}

const round = (value) => Math.round(value * 100) / 100;

/** Element types, shape kinds and rounded relative frames at the default size. */
function layoutFingerprint(template, theme) {
  const size = defaultSize(template);
  return JSON.stringify(
    template
      .build(size, theme)
      .elements.map((element) => [
        element.type,
        element.type === 'shape' ? element.shape : '',
        round(element.frame.xMm / size.widthMm),
        round(element.frame.yMm / size.heightMm),
        round(element.frame.wMm / size.widthMm),
        round(element.frame.hMm / size.heightMm),
        Math.round(element.frame.rotationDeg ?? 0),
      ]),
  );
}

const THEME_CASES = PROMO_TEMPLATES.flatMap((template) =>
  template.themes.map((theme) => ({ template, theme })),
);

const CUSTOM_ARTBOARD_CASES = THEME_CASES.flatMap(({ template, theme }) =>
  CUSTOM_ARTBOARDS.map((artboard) => ({ template, theme, ...artboard })),
);

describe('promo template pack', () => {
  it('ships A to J in order, right after the Arabic set', () => {
    assert.deepEqual(
      PROMO_TEMPLATES.map((template) => template.id),
      EXPECTED.map((entry) => entry.id),
    );
    const ids = TEMPLATES.map((template) => template.id);
    const firstPromo = ids.indexOf(EXPECTED[0].id);
    assert.equal(firstPromo, ids.indexOf(ARABIC_TEMPLATES[ARABIC_TEMPLATES.length - 1].id) + 1);
    assert.deepEqual(
      ids.slice(firstPromo, firstPromo + EXPECTED.length),
      EXPECTED.map((entry) => entry.id),
    );
    assert.equal(new Set(ids).size, ids.length);
    for (const { id } of EXPECTED) {
      assert.equal(getTemplate(`${id}:missing-theme`).id, id);
    }
  });

  itEach(EXPECTED)('$id opens at its size, in its category and adapts to its sizes', (entry) => {
    const template = getTemplate(entry.id);
    assert.equal(template.category, entry.category);
    assert.equal(template.defaultSizeId, entry.size);
    assert.deepEqual(template.suitedSizes, entry.suited);
    atLeast(template.themes.length, 2);
    assert.equal(new Set(template.themes.map((theme) => theme.id)).size, template.themes.length);
  });

  itEach(PROMO_TEMPLATES.filter((template) => template.rtl))(
    '$id speaks Arabic in the gallery',
    (template) => {
      assert.equal(ARABIC.test(template.name), true);
      assert.equal(ARABIC.test(template.description), true);
      assert.equal(ARABIC.test(template.bestFor), true);
      includes(template.tags, 'عربي');
      for (const theme of template.themes) {
        assert.equal(ARABIC.test(theme.name), true, theme.id);
      }
    },
  );

  it('keeps the Sale Band in English with an Arabic search tag', () => {
    const template = getTemplate('sale-band-banner');
    assert.ok(!template.rtl);
    assert.equal(ARABIC.test(template.name + template.description), false);
    for (const tag of ['sale', 'banner', 'web banner', 'percent', 'تخفيضات']) {
      includes(template.tags, tag);
    }
  });

  it('seeds a sample product only where the design shows one', () => {
    for (const template of PROMO_TEMPLATES) {
      const seeded = SEEDED.has(template.id);
      assert.equal(template.seedProduct === true, seeded, template.id);
      assert.equal(template.defaults !== undefined, seeded, template.id);
      if (!template.defaults) continue;
      assert.equal(template.defaults.locale, 'ar-EG');
      assert.equal(template.defaults.currency, 'EGP');
    }
    assert.deepEqual(getTemplate('promo-discount-smile').defaults?.product, {
      name: 'Basmati rice',
      nameAr: 'الأرز البسمتي',
      price: 6000,
      oldPrice: 10000,
      packQty: 1,
      unit: 'kg',
      brand: 'عطارة النور',
      category: 'أرز',
      note: 'خصم على الأرز البسمتي',
      validUntil: 'نهاية الأسبوع',
    });
    for (const id of ['promo-discount-leaderboard', 'promo-discount-tower']) {
      assert.deepEqual(getTemplate(id).defaults, getTemplate('promo-discount-smile').defaults);
    }
    assert.deepEqual(getTemplate('promo-spice-split').defaults?.product, {
      name: 'Al Nour spice box',
      nameAr: 'علبة بهارات عطارة النور',
      price: 15000,
      oldPrice: 30000,
      unit: 'pack',
      brand: 'عطارة النور',
      category: 'بهارات',
      note: 'تسوق الآن',
      validUntil: 'نفاد الكمية',
    });
  });

  itEach(THEME_CASES)(
    'builds $template.id / $theme.id with readable, bounded copy',
    ({ template, theme }) => {
      const size = defaultSize(template);
      const { elements } = template.build(size, theme);
      expectBounded(elements, size);
      expectDurableShapes(elements);

      const texts = elements.filter((element) => element.type === 'text');
      above(texts.length, 0);
      for (const element of texts) {
        if (isArabicCopy(element.content)) {
          assert.equal(element.style.fontToken, 'cairo', element.id);
          assert.equal(element.style.rtl, true, element.id);
          const allowed = ARABIC_LEFT_ALIGNED.has(`${template.id}/${element.id}`)
            ? ['left']
            : ['right', 'center'];
          includes(allowed, element.style.align, element.id);
        } else {
          assert.equal(element.style.rtl, false, element.id);
        }
      }

      for (const element of elements.filter((candidate) => candidate.type === 'image')) {
        assert.equal(element.name, PHOTO_NAME);
        assert.equal(element.src, '');
      }
    },
  );

  itEach(CUSTOM_ARTBOARD_CASES)(
    'keeps $template.id / $theme.id bounded on a $artboard custom artboard',
    ({ template, theme, widthMm, heightMm }) => {
      const size = { widthMm, heightMm };
      const { elements } = template.build(size, theme);
      expectBounded(elements, size);
      expectDurableShapes(elements);
    },
  );
});

describe('template catalogue layouts', () => {
  it('never ships two templates with the same layout', () => {
    const owners = new Map();
    for (const template of TEMPLATES) {
      const key = layoutFingerprint(template, template.themes[0]);
      owners.set(key, [...(owners.get(key) ?? []), template.id]);
    }
    const shared = [...owners.values()].filter((ids) => ids.length > 1);
    assert.deepEqual(shared, []);
  });

  it('gives every theme of a template its own look', () => {
    const repeats = [];
    for (const template of TEMPLATES) {
      const size = defaultSize(template);
      const seen = new Map();
      for (const theme of template.themes) {
        const key = JSON.stringify(template.build(size, theme));
        const twin = seen.get(key);
        if (twin) repeats.push(`${template.id}: ${twin} = ${theme.id}`);
        seen.set(key, theme.id);
      }
    }
    assert.deepEqual(repeats, []);
  });
});
