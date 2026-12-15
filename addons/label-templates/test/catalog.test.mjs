import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import {
  ALL_TEMPLATES,
  LABEL_TEMPLATES,
  SPECIALTY_TEMPLATES,
  STOCK_SIZES,
  TEMPLATE_CATEGORIES,
  TEMPLATES,
  defaultSize,
  getTemplate,
} from '../dist/index.js';
import { GALLERY_STOCK, customSize, galleryStock } from './galleryStock.mjs';
import { ARABIC, assertDurableShape } from './helpers.mjs';

/** The values the label schema (src/model.ts) allows, for checking built elements. */
const SCHEMA = {
  category: ['ads', 'grocery', 'clothing', 'sale', 'seasonal', 'minimal', 'bold', 'labels'],
  sizeCategory: ['grocery', 'clothing', 'sheet', 'roll', 'sign', 'social', 'custom'],
  currency: ['EGP', 'USD', 'EUR', 'GBP', 'SAR', 'AED', 'MAD', 'JOD', 'KWD', 'QAR', 'BHD', 'OMR'],
  unit: ['kg', 'g', 'l', 'ml', 'pc', 'pack', 'm'],
  fontToken: ['inter', 'archivo', 'oswald', 'cairo'],
  weight: [400, 700],
  align: ['left', 'center', 'right'],
  valign: ['top', 'middle', 'bottom'],
  textCase: ['none', 'uppercase', 'lowercase', 'titlecase'],
  priceField: [
    'price',
    'oldPrice',
    'unitPrice',
    'saveAmount',
    'pricePerPack',
    'multiBuyPrice',
    'multiBuyUnit',
    'priceExVat',
    'vatAmount',
  ],
  currencyDisplay: ['symbol', 'code', 'word', 'none'],
  currencyPosition: ['before', 'after'],
  centsStyle: ['inline', 'superscript', 'hidden'],
  shape: [
    'rect',
    'ellipse',
    'starburst',
    'ribbon',
    'triangle',
    'path',
    'hexagon',
    'octagon',
    'pentagon',
    'chevron',
    'star',
    'diamond',
    'cross',
    'arrow-right',
    'arrow-left',
    'arrow-up',
    'arrow-down',
    'parallelogram',
    'trapezoid',
    'heart',
    'cloud',
    'speech-bubble',
    'pill',
    'ring',
    'semicircle',
    'callout',
    'kite',
    'rhombus',
    'decagon',
    'heptagon',
  ],
  symbology: ['EAN13', 'EAN8', 'UPC', 'CODE128', 'CODE39', 'ITF14'],
  codeSource: ['barcode', 'sku', 'literal'],
  ecLevel: ['L', 'M', 'Q', 'H'],
  fit: ['contain', 'cover', 'fill'],
  dash: ['solid', 'dashed', 'dotted'],
  orientation: ['horizontal', 'vertical'],
  showWhen: ['onSale', 'has', 'lacks'],
  showWhenField: [
    'oldPrice',
    'multiBuy',
    'validFrom',
    'validUntil',
    'note',
    'nameAr',
    'brand',
    'origin',
    'sizes',
    'imageSrc',
    'barcode',
    'sku',
    'category',
    'unitPrice',
  ],
};

/**
 * Templates whose minimum size and default stock disagree, left for a design
 * decision: the Bakery Card's 52 × 74 mm minimum is a portrait card, its
 * 50 × 30 mm default a small thermal label, and either could be the mistake.
 * Delete an entry once it is decided; an entry that no longer applies fails.
 */
const MINIMUM_ABOVE_DEFAULT_STOCK = new Set(['specialty-bakery']);

const PAINT = /^#(?:[0-9a-f]{3}|[0-9a-f]{6}|[0-9a-f]{8})$/i;
const isPaint = (value) => value === 'transparent' || PAINT.test(value);
const finite = (value) => typeof value === 'number' && Number.isFinite(value);
const nonEmpty = (value) => typeof value === 'string' && value.trim() !== '';
const optional = (value, check) => value === undefined || check(value);

const THEME_CASES = ALL_TEMPLATES.flatMap((template) =>
  template.themes.map((theme) => ({ template, theme })),
);

function builtAtDefaultSize(template, theme) {
  return template.build(defaultSize(template), theme);
}

/** Each element, of every theme, that runs past the label at a size `sizesOf` names. */
function overflowing(sizesOf) {
  const found = new Set();
  for (const { template, theme } of THEME_CASES) {
    for (const [name, size] of sizesOf(template)) {
      for (const { id, frame } of template.build(size, theme).elements) {
        const past = Math.max(
          -frame.xMm,
          -frame.yMm,
          frame.xMm + frame.wMm - size.widthMm,
          frame.yMm + frame.hMm - size.heightMm,
        );
        if (past > 0.01) {
          found.add(`${template.id}/${id}: ${name}, ${size.widthMm} × ${size.heightMm} mm`);
        }
      }
    }
  }
  return [...found];
}

/** Everything about one element the schema would not accept, as readable lines. */
function elementProblems(element) {
  const problems = [];
  const check = (ok, what) => {
    if (!ok) problems.push(`${element.id}: ${what}`);
  };
  const { frame } = element;
  check(nonEmpty(element.id), 'has no id');
  check(
    [frame.xMm, frame.yMm, frame.wMm, frame.hMm].every(finite) && frame.wMm >= 0 && frame.hMm >= 0,
    `frame ${JSON.stringify(frame)}`,
  );
  check(optional(frame.rotationDeg, finite), 'rotation');
  check(
    optional(element.opacity, (o) => finite(o) && o >= 0 && o <= 1),
    'opacity',
  );
  check(
    optional(
      element.showWhen,
      (rule) =>
        SCHEMA.showWhen.includes(rule.when) &&
        (rule.when === 'onSale' || SCHEMA.showWhenField.includes(rule.field)),
    ),
    'showWhen',
  );
  const textStyle = (style) => {
    check(SCHEMA.fontToken.includes(style.fontToken), `font ${style.fontToken}`);
    check(SCHEMA.weight.includes(style.weight), `weight ${style.weight}`);
    check(finite(style.sizePt) && style.sizePt > 0, `size ${style.sizePt}`);
    check(isPaint(style.color), `colour ${style.color}`);
    check(SCHEMA.align.includes(style.align), `align ${style.align}`);
    check(SCHEMA.valign.includes(style.valign), `valign ${style.valign}`);
    check(finite(style.lineHeight) && style.lineHeight > 0, 'line height');
    check(optional(style.letterSpacing, finite), 'letter spacing');
    check(
      optional(style.textCase, (c) => SCHEMA.textCase.includes(c)),
      'text case',
    );
    check(
      optional(style.stroke, (s) => isPaint(s.color) && finite(s.widthMm) && s.widthMm >= 0),
      'text stroke',
    );
    check(
      optional(
        style.shadow,
        (s) => isPaint(s.color) && [s.dxMm, s.dyMm, s.blurMm].every(finite) && s.blurMm >= 0,
      ),
      'text shadow',
    );
  };
  const background = (value) =>
    optional(
      value,
      (b) => isPaint(b.fill) && finite(b.radiusMm) && b.radiusMm >= 0 && finite(b.paddingMm),
    );
  switch (element.type) {
    case 'text':
      check(typeof element.content === 'string', 'content');
      textStyle(element.style);
      check(background(element.background), 'text background');
      break;
    case 'price':
      check(SCHEMA.priceField.includes(element.field), `field ${element.field}`);
      textStyle(element.style);
      check(SCHEMA.currencyDisplay.includes(element.style.currencyDisplay), 'currency display');
      check(SCHEMA.currencyPosition.includes(element.style.currencyPosition), 'currency position');
      check(SCHEMA.centsStyle.includes(element.style.centsStyle), 'cents style');
      check(
        finite(element.style.centsScale) &&
          element.style.centsScale > 0 &&
          element.style.centsScale <= 1,
        'cents scale',
      );
      check(background(element.background), 'price background');
      break;
    case 'barcode':
      check(SCHEMA.symbology.includes(element.symbology), `symbology ${element.symbology}`);
      check(SCHEMA.codeSource.includes(element.source), 'source');
      check(element.source !== 'literal' || nonEmpty(element.literal), 'literal');
      check(isPaint(element.color) && isPaint(element.background), 'barcode colours');
      break;
    case 'qrcode':
      check(SCHEMA.codeSource.includes(element.source), 'source');
      check(element.source !== 'literal' || nonEmpty(element.literal), 'literal');
      check(SCHEMA.ecLevel.includes(element.ecLevel), 'error correction');
      check(isPaint(element.color) && isPaint(element.background), 'QR colours');
      check(finite(element.margin) && element.margin >= 0, 'margin');
      break;
    case 'image':
      check(typeof element.src === 'string', 'src');
      check(SCHEMA.fit.includes(element.fit), `fit ${element.fit}`);
      check(
        optional(element.radiusMm, (r) => finite(r) && r >= 0),
        'radius',
      );
      break;
    case 'shape':
      check(SCHEMA.shape.includes(element.shape), `shape ${element.shape}`);
      check(isPaint(element.fill), `fill ${element.fill}`);
      check(
        optional(element.gradient, (g) => isPaint(g.from) && isPaint(g.to) && finite(g.angleDeg)),
        'gradient',
      );
      check(
        optional(element.stroke, (s) => isPaint(s.color) && finite(s.widthMm) && s.widthMm >= 0),
        'stroke',
      );
      check(
        optional(element.radiusMm, (r) => finite(r) && r >= 0),
        'radius',
      );
      check(
        optional(element.points, (p) => Number.isInteger(p) && p >= 3),
        'points',
      );
      check(element.shape !== 'path' || Array.isArray(element.vertices), 'path without vertices');
      check(
        optional(
          element.shadow,
          (s) => isPaint(s.color) && [s.dxMm, s.dyMm, s.blurMm].every(finite),
        ),
        'shadow',
      );
      break;
    case 'line':
      check(SCHEMA.orientation.includes(element.orientation), 'orientation');
      check(isPaint(element.stroke.color), 'line colour');
      check(finite(element.stroke.widthMm) && element.stroke.widthMm > 0, 'line width');
      check(
        optional(element.stroke.dash, (d) => SCHEMA.dash.includes(d)),
        'dash',
      );
      break;
    default:
      problems.push(`${element.id}: unknown element type ${element.type}`);
  }
  return problems;
}

describe('template registry', () => {
  it('gives every template its own id', () => {
    const ids = ALL_TEMPLATES.map((template) => template.id);
    const repeated = ids.filter((id, index) => ids.indexOf(id) !== index);
    assert.deepEqual(repeated, []);
  });

  it('keeps ids to the kebab-case a saved design can point back at', () => {
    for (const { id } of ALL_TEMPLATES) {
      assert.match(id, /^[a-z0-9]+(?:-[a-z0-9]+)*$/);
    }
  });

  it('lists the gallery, label and specialty sets once each', () => {
    assert.equal(
      ALL_TEMPLATES.length,
      TEMPLATES.length + LABEL_TEMPLATES.length + SPECIALTY_TEMPLATES.length,
    );
    assert.deepEqual(ALL_TEMPLATES, [...TEMPLATES, ...LABEL_TEMPLATES, ...SPECIALTY_TEMPLATES]);
  });

  it('finds every template by id, with or without a theme', () => {
    for (const template of ALL_TEMPLATES) {
      assert.equal(getTemplate(template.id), template);
      for (const theme of template.themes) {
        assert.equal(getTemplate(`${template.id}:${theme.id}`), template);
      }
    }
  });

  it('files the gallery set under the gallery categories and the rest under labels', () => {
    const gallery = TEMPLATE_CATEGORIES.map((category) => category.id).filter((id) => id !== 'all');
    for (const template of TEMPLATES) assert.ok(gallery.includes(template.category), template.id);
    for (const template of [...LABEL_TEMPLATES, ...SPECIALTY_TEMPLATES]) {
      assert.equal(template.category, 'labels', template.id);
    }
  });
});

describe('template metadata', () => {
  it('describes every template for the gallery', () => {
    for (const template of ALL_TEMPLATES) {
      assert.ok(SCHEMA.category.includes(template.category), template.id);
      for (const field of ['name', 'description', 'bestFor']) {
        assert.ok(nonEmpty(template[field]), `${template.id} ${field}`);
      }
      assert.ok(template.tags.length > 0, `${template.id} tags`);
      assert.ok(template.tags.every(nonEmpty), `${template.id} tags`);
      assert.equal(new Set(template.tags).size, template.tags.length, `${template.id} tags`);
    }
  });

  it('gives every template themes with their own ids and valid colours', () => {
    for (const template of ALL_TEMPLATES) {
      assert.ok(template.themes.length > 0, template.id);
      const ids = template.themes.map((theme) => theme.id);
      assert.equal(new Set(ids).size, ids.length, template.id);
      for (const theme of template.themes) {
        assert.ok(nonEmpty(theme.id) && !theme.id.includes(':'), `${template.id} ${theme.id}`);
        assert.ok(nonEmpty(theme.name), `${template.id}/${theme.id} name`);
        for (const key of ['accent', 'accentInk', 'ink', 'muted', 'paper']) {
          assert.match(theme[key], PAINT, `${template.id}/${theme.id} ${key}`);
        }
      }
    }
  });

  it('suggests regional defaults the label schema accepts', () => {
    for (const template of ALL_TEMPLATES) {
      if (template.seedProduct) assert.ok(template.defaults, `${template.id} seeds nothing`);
      const defaults = template.defaults;
      if (!defaults) continue;
      assert.match(defaults.locale, /^[a-z]{2}-[A-Z]{2}$/, template.id);
      assert.ok(SCHEMA.currency.includes(defaults.currency), template.id);
      const { product } = defaults;
      assert.ok(!('id' in product), `${template.id} sample has an id`);
      assert.ok(nonEmpty(product.name), `${template.id} sample name`);
      assert.ok(Number.isInteger(product.price) && product.price >= 0, `${template.id} price`);
      if (product.oldPrice !== undefined) {
        assert.ok(Number.isInteger(product.oldPrice), `${template.id} old price`);
        assert.ok(product.oldPrice > product.price, `${template.id} old price`);
      }
      assert.ok(
        optional(product.unit, (unit) => SCHEMA.unit.includes(unit)),
        template.id,
      );
    }
  });
});

describe('template sizes', () => {
  it('opens every template on a known stock size', () => {
    for (const template of ALL_TEMPLATES) {
      assert.ok(template.defaultSizeId in STOCK_SIZES, `${template.id}: ${template.defaultSizeId}`);
    }
  });

  it('keeps only stock sizes a template opens on, each with a real size', () => {
    const used = new Set(ALL_TEMPLATES.map((template) => template.defaultSizeId));
    for (const [id, size] of Object.entries(STOCK_SIZES)) {
      assert.ok(used.has(id), `${id} is unused`);
      assert.ok(finite(size.widthMm) && size.widthMm > 0, id);
      assert.ok(finite(size.heightMm) && size.heightMm > 0, id);
    }
  });

  it('sizes each stock as the copy of the gallery catalog does', () => {
    for (const [id, size] of Object.entries(STOCK_SIZES)) {
      const stock = GALLERY_STOCK.find((candidate) => candidate.id === id);
      assert.deepEqual(stock && { widthMm: stock.widthMm, heightMm: stock.heightMm }, size, id);
    }
  });

  it('names the size categories each layout suits, once each', () => {
    for (const template of ALL_TEMPLATES) {
      assert.ok(template.suitedSizes.length > 0, template.id);
      assert.equal(new Set(template.suitedSizes).size, template.suitedSizes.length, template.id);
      for (const category of template.suitedSizes) {
        assert.ok(SCHEMA.sizeCategory.includes(category), `${template.id}: ${category}`);
      }
    }
  });

  it('gives any minimum size a positive width and height', () => {
    for (const template of ALL_TEMPLATES) {
      if (!template.minSizeMm) continue;
      const { widthMm, heightMm } = template.minSizeMm;
      assert.ok(finite(widthMm) && widthMm > 0 && finite(heightMm) && heightMm > 0, template.id);
    }
  });

  it('never sets a minimum size above the stock a template opens on', () => {
    const above = ALL_TEMPLATES.filter((template) => {
      if (!template.minSizeMm) return false;
      const stock = defaultSize(template);
      return (
        template.minSizeMm.widthMm > stock.widthMm + 1e-9 ||
        template.minSizeMm.heightMm > stock.heightMm + 1e-9
      );
    }).map((template) => template.id);
    assert.deepEqual(above, [...MINIMUM_ABOVE_DEFAULT_STOCK]);
  });
});

describe('built elements', () => {
  it('builds every theme into elements the label schema accepts', () => {
    const problems = [];
    for (const { template, theme } of THEME_CASES) {
      const built = builtAtDefaultSize(template, theme);
      const where = `${template.id}/${theme.id}`;
      if (!isPaint(built.background.fill))
        problems.push(`${where}: background ${built.background.fill}`);
      const ids = built.elements.map((element) => element.id);
      if (new Set(ids).size !== ids.length) problems.push(`${where}: repeated element ids`);
      for (const element of built.elements) {
        for (const problem of elementProblems(element)) problems.push(`${where} ${problem}`);
        assertDurableShape(element, `${where} ${element.id}`);
      }
    }
    assert.deepEqual(problems, []);
  });

  it('keeps every element on its default stock', () => {
    assert.deepEqual(overflowing((template) => [['default stock', defaultSize(template)]]), []);
  });

  it('keeps every element on its stock turned on its side, and squared', () => {
    const sizes = (template) => {
      const { widthMm, heightMm } = defaultSize(template);
      const side = Math.max(widthMm, heightMm);
      return [
        ['stock on its side', customSize(template, heightMm, widthMm)],
        ['square', customSize(template, side, side)],
      ];
    };
    assert.deepEqual(overflowing(sizes), []);
  });

  it('keeps every element on every stock the gallery offers', () => {
    assert.deepEqual(
      overflowing((template) => galleryStock(template).map((stock) => [stock.id, stock])),
      [],
    );
  });

  it('builds the same elements every time', () => {
    for (const { template, theme } of THEME_CASES) {
      assert.deepEqual(builtAtDefaultSize(template, theme), builtAtDefaultSize(template, theme));
    }
  });
});

describe('right-to-left templates', () => {
  const textOf = (template) =>
    template.themes.flatMap((theme) =>
      builtAtDefaultSize(template, theme).elements.filter((element) => element.type === 'text'),
    );
  const literal = (content) => content.replace(/\{[^}]*\}/g, '');
  const arabicCopy = (element) =>
    ARABIC.test(literal(element.content)) || element.content.includes('{nameAr}');

  it('sets every line of Arabic copy right to left', () => {
    const leftToRight = [];
    for (const template of ALL_TEMPLATES) {
      for (const element of textOf(template)) {
        if (arabicCopy(element) && element.style.rtl !== true) {
          leftToRight.push(`${template.id}/${element.id}`);
        }
      }
    }
    assert.deepEqual([...new Set(leftToRight)], []);
  });

  it('flags a design rtl only when it sets right-to-left copy for an Arabic locale', () => {
    for (const template of ALL_TEMPLATES.filter((candidate) => candidate.rtl)) {
      assert.ok(
        textOf(template).some((element) => element.style.rtl === true),
        `${template.id} draws no right-to-left copy`,
      );
      if (template.defaults) assert.match(template.defaults.locale, /^ar-/, template.id);
    }
  });

  it('marks every design with Arabic copy as Arabic', () => {
    const unmarked = ALL_TEMPLATES.filter(
      (template) =>
        textOf(template).some(arabicCopy) &&
        !template.rtl &&
        !template.tags.includes('arabic') &&
        !template.defaults?.locale.startsWith('ar-'),
    ).map((template) => template.id);
    assert.deepEqual(unmarked, []);
  });
});
