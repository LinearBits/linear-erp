import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { ARABIC_TEMPLATES, TEMPLATES, defaultSize, getTemplate } from '../dist/index.js';
import { above, atLeast, atMost, closeTo, includes, itEach } from './helpers.mjs';

const ARABIC = /[\u0600-\u06ff]/;
const EXPECTED_IDS = [
  'arabic-weekly-grocery',
  'arabic-ramadan-lantern',
  'arabic-eid-celebration',
  'arabic-white-friday',
  'arabic-fashion-edit',
  'arabic-electronics-flash',
  'arabic-fresh-market',
  'arabic-grand-opening',
  'arabic-back-to-school',
  'arabic-thursday-offer',
  'arabic-summer-sale',
  'arabic-pharmacy-wellness',
  'arabic-furniture-decor',
  'arabic-toys-kids',
  'arabic-coffee-shop',
  'arabic-beauty-cosmetics',
  'arabic-sports-fitness',
  'arabic-bakery-pastry',
  'arabic-clearance-blowout',
  'arabic-weekend-mega',
  'arabic-royal-oud',
  'arabic-cyber-gaming',
  'arabic-organic-farm',
  'arabic-artisan-roastery',
  'arabic-auto-care',
  'arabic-abaya-boutique',
  'arabic-shoes-sneakers',
  'arabic-buy-one-get-one',
  'arabic-half-price',
  'arabic-butchery-fresh',
  'arabic-flash-deal',
  'arabic-mega-savings',
  'arabic-exclusive-discounts',
  'arabic-price-crusher',
  'arabic-limited-time',
  'arabic-shopping-festival',
  'arabic-up-to-70',
  'arabic-wholesale-market',
  'arabic-one-day-only',
  'arabic-branch-opening',
  'arabic-season-clearance',
  'arabic-family-bundle',
  'arabic-unmissable-deal',
  'arabic-dream-prices',
  'arabic-national-heritage',
  'arabic-blessed-friday',
  'arabic-fixed-price',
  'arabic-vip-loyalty',
  'arabic-warehouse-liquidation',
  'arabic-tiered-bulk',
  'arabic-mothers-day',
  'arabic-gold-jewelry',
  'arabic-restaurant-menu',
  'arabic-electronics-bundle',
  'arabic-summer-splash',
  'arabic-back-to-eid',
  'arabic-real-estate',
  'arabic-pharmacy-combo',
  'arabic-kids-party',
  'arabic-travel-tourism',
];

/** Egyptian posters print Western digits left to right, as the reference does. */
const WESTERN_DIGIT_TEMPLATES = new Set(['arabic-thursday-offer']);

const THEME_CASES = ARABIC_TEMPLATES.flatMap((template) =>
  template.themes.map((theme) => ({ template, theme })),
);

const CUSTOM_ARTBOARDS = [
  { artboard: 'narrow', widthMm: 90, heightMm: 160 },
  { artboard: 'wide', widthMm: 320, heightMm: 90 },
];

const CUSTOM_ARTBOARD_CASES = THEME_CASES.flatMap(({ template, theme }) =>
  CUSTOM_ARTBOARDS.map((artboard) => ({ template, theme, ...artboard })),
);

describe('Arabic retail template catalog', () => {
  it('ships the complete Arabic campaign set through the main catalog', () => {
    assert.deepEqual(
      ARABIC_TEMPLATES.map((template) => template.id),
      EXPECTED_IDS,
    );
    assert.deepEqual(
      new Set(ARABIC_TEMPLATES.map((template) => template.category)),
      new Set(['ads', 'seasonal', 'sale', 'clothing', 'grocery', 'bold', 'minimal']),
    );

    for (const id of EXPECTED_IDS) {
      assert.equal(
        TEMPLATES.some((template) => template.id === id),
        true,
      );
      assert.equal(getTemplate(`${id}:missing-theme`).id, id);
    }
  });

  itEach(ARABIC_TEMPLATES)(
    '$name provides Arabic discovery copy and regional defaults',
    (template) => {
      assert.equal(template.rtl, true);
      assert.equal(ARABIC.test(template.name), true);
      assert.equal(ARABIC.test(template.description), true);
      assert.equal(ARABIC.test(template.bestFor), true);
      assert.equal(
        template.tags.some((tag) => ARABIC.test(tag)),
        true,
      );
      atLeast(template.themes.length, 2);

      assert.match(template.defaults?.locale, /^ar-[A-Z]{2}$/);
      assert.match(template.defaults?.currency, /^(SAR|AED|EGP|MAD|JOD|KWD)$/);
      assert.match(template.defaults?.product.nameAr, ARABIC);
      above(template.defaults?.product.price, 0);
      above(template.defaults?.product.oldPrice, template.defaults?.product.price ?? 0);
    },
  );

  itEach(THEME_CASES)(
    'builds $template.name / $theme.name as a bounded RTL ad',
    ({ template, theme }) => {
      const size = defaultSize(template);
      const built = template.build(size, theme);
      assert.equal(
        built.elements.some((element) => element.type === 'image'),
        true,
      );
      assert.equal(
        built.elements.some((element) => element.type === 'price'),
        true,
      );
      assert.equal(
        new Set(built.elements.map((element) => element.id)).size,
        built.elements.length,
      );

      for (const element of built.elements) {
        atLeast(element.frame.xMm, 0);
        atLeast(element.frame.yMm, 0);
        atMost(element.frame.xMm + element.frame.wMm, size.widthMm);
        atMost(element.frame.yMm + element.frame.hMm, size.heightMm);
      }

      const arabicText = built.elements.filter(
        (element) =>
          element.type === 'text' &&
          (ARABIC.test(element.content) || element.content.includes('{nameAr}')),
      );
      above(arabicText.length, 0);
      for (const element of arabicText) {
        assert.equal(element.style.fontToken, 'cairo');
        assert.equal(element.style.rtl, true);
        includes(['right', 'center'], element.style.align);
      }

      const prices = built.elements.filter((element) => element.type === 'price');
      for (const element of prices) {
        assert.equal(element.style.rtl, !WESTERN_DIGIT_TEMPLATES.has(template.id));
        assert.equal(element.style.arabicNumerals, !WESTERN_DIGIT_TEMPLATES.has(template.id));
        assert.equal(element.style.currencyPosition, 'after');
      }
    },
  );

  itEach(CUSTOM_ARTBOARD_CASES)(
    'keeps $template.name / $theme.name uniquely-IDed and bounded on a $artboard custom artboard',
    ({ template, theme, widthMm, heightMm }) => {
      const built = template.build({ widthMm, heightMm }, theme);
      assert.equal(
        new Set(built.elements.map((element) => element.id)).size,
        built.elements.length,
      );

      for (const element of built.elements) {
        atLeast(element.frame.xMm, 0);
        atLeast(element.frame.yMm, 0);
        atMost(element.frame.xMm + element.frame.wMm, widthMm);
        atMost(element.frame.yMm + element.frame.hMm, heightMm);
      }
    },
  );
});

describe('Thursday offer poster', () => {
  const template = getTemplate('arabic-thursday-offer');

  function build(themeId) {
    const theme =
      template.themes.find((candidate) => candidate.id === themeId) ?? template.themes[0];
    return template.build(defaultSize(template), theme);
  }

  it('opens on a 3:4 poster with its own sample product', () => {
    const size = defaultSize(template);
    closeTo(size.heightMm / size.widthMm, 4 / 3, 6);
    assert.equal(template.seedProduct, true);
    assert.equal(template.defaults?.currency, 'EGP');
    assert.partialDeepStrictEqual(template.defaults?.product, {
      price: 7000,
      oldPrice: 7500,
    });
  });

  it('keeps all of its copy as literal text that can be retyped', () => {
    const texts = build().elements.filter((element) => element.type === 'text');
    assert.deepEqual(
      texts.map((element) => element.content),
      ['عرض', 'يوم الخميس', 'عطارة', 'النور', 'وفرت', 'زيت عافية ذرة\nوزيت شطارة'],
    );
  });

  it('leaves one empty photo slot for the uploaded product image', () => {
    const photos = build().elements.filter((element) => element.type === 'image');
    assert.equal(photos.length, 1);
    assert.equal(photos[0].src, '');
  });
});
