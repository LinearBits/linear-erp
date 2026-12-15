import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { getLabelSize } from '../catalog/sizes';
import { TEMPLATES } from '@linearbits/label-templates';
import { instantiateTemplate } from '../templates/instantiate';
import type { Product, ProjectSettings, ResolvedPrimitive } from '../types';
import {
  BINDING_TOKENS,
  modifierIssues,
  previewBindings,
  renameToken,
  resolveBindings,
  resolvePreviewBindings,
  tokenExample,
  tokenRanges,
  tokenValue,
  unknownTokens,
  usedTokens,
  variableTokens,
} from './bindings';
import { resolveLabel } from './labelRender';
import { labelToSvg } from './svgExport';
import { approximateMeasurer } from './textMeasure';

const settings: ProjectSettings = {
  currency: 'EGP',
  locale: 'en-EG',
  showUnitPrice: true,
  unitPriceBasis: 'kg',
  charmEnding: 'none',
  storeName: 'Nile Market',
};

const product: Product = {
  id: 'p1',
  name: 'Basmati Rice 1kg',
  nameAr: 'أرز بسمتي',
  price: 8999,
  oldPrice: 10999,
  packQty: 1,
  unit: 'kg',
  sku: 'SKU-1',
  barcode: '6221031492105',
  sizes: ['S', 'M'],
};

describe('resolveBindings', () => {
  it('substitutes product fields', () => {
    expect(resolveBindings('{name}', { product, settings })).toBe('Basmati Rice 1kg');
    expect(resolveBindings('{sku} / {barcode}', { product, settings })).toBe(
      'SKU-1 / 6221031492105',
    );
    expect(resolveBindings('{sizes}', { product, settings })).toBe('S / M');
  });

  it('keeps Arabic templates useful when an Arabic product name is missing', () => {
    expect(
      resolveBindings('{nameAr}', {
        product: { ...product, nameAr: undefined },
        settings,
      }),
    ).toBe(product.name);
    expect(
      resolveBindings('{nameAr}', {
        product: { ...product, nameAr: '  ' },
        settings,
      }),
    ).toBe(product.name);
  });

  it('computes discount fields', () => {
    expect(resolveBindings('{pctOff}', { product, settings })).toBe('18');
    expect(resolveBindings('{save}', { product, settings })).toContain('20.00');
  });

  it('floors the percent off on the printed badge and its preview', () => {
    const deep = { ...product, oldPrice: 10000, price: 40 };
    expect(resolveBindings('-{pctOff}%\nOFF', { product: deep, settings })).toBe('-99%\nOFF');
    const pctOff = BINDING_TOKENS.find((candidate) => candidate.id === 'pctOff');
    expect(pctOff && tokenExample(pctOff, { product: deep, settings })).toBe('99');
    expect(
      resolveBindings('-{pctOff}%\nOFF', {
        product: { ...product, oldPrice: 10000, price: 0 },
        settings,
      }),
    ).toBe('-100%\nOFF');
    expect(
      resolveBindings('-{pctOff}%\nOFF', {
        product: { ...product, oldPrice: 2000, price: 1995 },
        settings,
      }),
    ).toBe('');
  });

  it('formats money with the project currency', () => {
    const out = resolveBindings('{price}', { product, settings });
    expect(out).toContain('89.99');
  });

  it('applies charm pricing and respects the unit-price toggle', () => {
    const charmed = { ...settings, charmEnding: '0.95' as const };
    expect(resolveBindings('{price}', { product, settings: charmed })).toContain('89.95');
    expect(
      resolveBindings('{unitPrice}', {
        product,
        settings: { ...settings, showUnitPrice: false },
      }),
    ).toBe('');
  });

  it('returns empty for product tokens without a product', () => {
    expect(resolveBindings('{name}', { product: null, settings })).toBe('');
    expect(resolveBindings('{store}', { product: null, settings })).toBe('Nile Market');
  });

  it('leaves unknown tokens untouched', () => {
    expect(resolveBindings('{nope}', { product, settings })).toBe('{nope}');
  });
});

describe('usedTokens', () => {
  it('lists only known tokens once', () => {
    expect(usedTokens('{name} {name} {price} {nope}')).toEqual(['name', 'price']);
  });
});

describe('previewBindings', () => {
  it('falls back to sample text when a token resolves empty', () => {
    const out = previewBindings('{brand}', {
      product: { ...product, brand: undefined },
      settings,
    });
    expect(out.length).toBeGreaterThan(0);
    expect(out).not.toBe('{brand}');
  });
});

describe('multi-buy tokens', () => {
  const deal: Product = { ...product, multiBuy: { qty: 2, price: 15000 } };

  it('writes the deal, the each-price and the saving', () => {
    expect(resolveBindings('{multiBuy}', { product: deal, settings })).toBe('2 for E£ 150.00');
    expect(resolveBindings('{multiBuyUnit}', { product: deal, settings })).toBe('E£ 75.00 each');
    expect(resolveBindings('{multiBuySave}', { product: deal, settings })).toBe('Save E£ 29.98');
  });

  it('uses the promo label when the retailer set one', () => {
    expect(
      resolveBindings('{multiBuy}', {
        product: {
          ...deal,
          multiBuy: { qty: 2, price: 8999, label: 'Buy 1 Get 1 Free' },
        },
        settings,
      }),
    ).toBe('Buy 1 Get 1 Free');
  });

  it('resolves to nothing when the product has no deal', () => {
    expect(resolveBindings('{multiBuy}', { product, settings })).toBe('');
    expect(resolveBindings('{multiBuyUnit}', { product, settings })).toBe('');
    expect(resolveBindings('{multiBuySave}', { product, settings })).toBe('');
  });

  it('resolves to nothing when the deal costs more than buying singles', () => {
    expect(
      resolveBindings('{multiBuySave}', {
        product: { ...deal, multiBuy: { qty: 2, price: 19000 } },
        settings,
      }),
    ).toBe('');
  });
});

describe('tokens in Arabic-numeral text', () => {
  const offer: Product = {
    id: 'p3',
    name: 'Rice',
    price: 4999,
    oldPrice: 6999,
    packQty: 500,
    unit: 'g',
    multiBuy: { qty: 2, price: 9000 },
  };
  const arabic = (token: string, item: Product | null = offer) =>
    tokenValue(token, { product: item, settings, arabicNumerals: true });

  it('write every money token in Arabic with the symbol after the amount', () => {
    expect(arabic('price')).toBe('٤٩٫٩٩ ج.م');
    expect(arabic('multiBuy')).toBe('٢ بـ ٩٠٫٠٠ ج.م');
    expect(arabic('multiBuyUnit')).toBe('٤٥٫٠٠ ج.م للقطعة');
    expect(arabic('multiBuySave')).toBe('وفّر ٩٫٩٨ ج.م');
    expect(arabic('unitPrice')).toBe('٩٩٫٩٨ ج.م/كجم');
    expect(arabic('unitPrice', { ...offer, packQty: 250, unit: 'ml' })).toBe('');
    expect(
      tokenValue('unitPrice', {
        product: offer,
        settings: { ...settings, unitPriceBasis: '100g' },
        arabicNumerals: true,
      }),
    ).toBe('١٠٫٠٠ ج.م/١٠٠ جم');
  });

  it('write the unit and pack size in Arabic', () => {
    expect(arabic('unit')).toBe('جم');
    expect(arabic('packQty', { ...offer, packQty: 1.5 })).toBe('١٫٥');
  });

  it('leave Latin text in English', () => {
    const latin = (token: string) => tokenValue(token, { product: offer, settings });
    expect(latin('multiBuy')).toBe('2 for E£ 90.00');
    expect(latin('multiBuyUnit')).toBe('E£ 45.00 each');
    expect(latin('multiBuySave')).toBe('Save E£ 9.98');
    expect(latin('unitPrice')).toBe('E£ 99.98/kg');
    expect(latin('unit')).toBe('g');
  });
});

describe('the date token', () => {
  beforeEach(() => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date(2026, 8, 15, 12));
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  const date = (locale: string, arabicNumerals: boolean) =>
    tokenValue('date', {
      product: null,
      settings: { ...settings, locale },
      arabicNumerals,
    });

  it("follows the element's numerals, not the project locale", () => {
    expect(date('en-EG', true)).toBe('١٥ سبتمبر ٢٠٢٦');
    expect(date('ar-EG', false)).toMatch(/^Sep\S* 15, 2026$|^15 Sep\S* 2026$/);
    expect(date('ar-EG', true)).toBe('١٥ سبتمبر ٢٠٢٦');
    expect(date('en-US', false)).toBe('Sep 15, 2026');
  });

  it("keeps a Latin locale's own language in Latin text", () => {
    expect(date('de-DE', false)).toMatch(/^15\. Sept?\.? 2026$/);
  });
});

describe('previews without a product', () => {
  it('show sample money in the project currency', () => {
    const usd = { ...settings, currency: 'USD' as const, locale: 'en-US' };
    const out = previewBindings('{price} / {unitPrice} / {multiBuy}', {
      product: null,
      settings: usd,
    });
    expect(out).not.toContain('E£');
    expect(out).toBe('$49.99 / $99.98/kg / 2 for $80.00');
  });

  it('sample a unit price for every basis, volume ones included', () => {
    const usd = { ...settings, currency: 'USD' as const, locale: 'en-US' };
    const unitPrice = (unitPriceBasis: ProjectSettings['unitPriceBasis'], arabicNumerals = false) =>
      previewBindings('{unitPrice}', {
        product: null,
        settings: { ...usd, unitPriceBasis },
        arabicNumerals,
      });
    expect(unitPrice('kg')).toBe('$99.98/kg');
    expect(unitPrice('100g')).toBe('$10.00/100 g');
    expect(unitPrice('l')).toBe('$99.98/l');
    expect(unitPrice('100ml')).toBe('$10.00/100 ml');
    for (const basis of ['l', '100ml'] as const) {
      expect(unitPrice(basis, true)).not.toContain('E£');
      expect(unitPrice(basis, true)).not.toBe('');
    }
  });

  it("scale the sample to the currency's minor units and numerals", () => {
    const kwd = { ...settings, currency: 'KWD' as const, locale: 'ar-KW' };
    expect(
      previewBindings('{price}', {
        product: null,
        settings: kwd,
        arabicNumerals: true,
      }),
    ).toBe('٤٩٫٩٩٠ د.ك');
  });

  it('keep sample copy for product text fields', () => {
    expect(
      previewBindings('{name} · {store}', {
        product: null,
        settings: { ...settings, storeName: '' },
      }),
    ).toBe('Basmati Rice 1kg · Nile Market');
  });
});

describe('texts whose tokens all resolve empty', () => {
  const bare: Product = { id: 'p2', name: 'Rice', price: 4999 };
  const noStore = { ...settings, storeName: '' };

  it('blank the whole text instead of printing the copy alone', () => {
    const ctx = { product: bare, settings: noStore };
    expect(resolveBindings('Offer ends {validUntil}', ctx)).toBe('');
    expect(resolveBindings('YOU SAVE {save}', ctx)).toBe('');
    expect(resolveBindings('-{pctOff}%\nOFF', ctx)).toBe('');
    expect(resolveBindings('اطلبه الآن من {store}', ctx)).toBe('');
    expect(resolveBindings('Offer ends {validUntil}', { product: null, settings })).toBe('');
  });

  it('keep the copy once any token has a value', () => {
    expect(
      resolveBindings('Offer ends {validUntil}', {
        product: { ...bare, validUntil: '31 Aug' },
        settings,
      }),
    ).toBe('Offer ends 31 Aug');
    expect(resolveBindings('{name} {validUntil}', { product: bare, settings })).toBe('Rice ');
    expect(resolveBindings('Printed {date}', { product: null, settings })).toMatch(/^Printed \S/);
  });

  it('treat a whitespace-only value as empty', () => {
    expect(
      resolveBindings('Note: {note}', {
        product: { ...bare, note: '   ' },
        settings,
      }),
    ).toBe('');
  });

  it('leave literal copy and unknown tokens alone', () => {
    const ctx = { product: bare, settings };
    expect(resolveBindings('While stocks last', ctx)).toBe('While stocks last');
    expect(resolveBindings('Ask about {nope}', ctx)).toBe('Ask about {nope}');
  });

  it('keep sample values in previews', () => {
    expect(previewBindings('Offer ends {validUntil}', { product: bare, settings })).toMatch(
      /^Offer ends (Aug 31|31 Aug)$/,
    );
  });

  it('tolerate content that is not a string', () => {
    const missing = undefined as unknown as string;
    expect(usedTokens(missing)).toEqual([]);
    expect(resolveBindings(missing, { product, settings })).toBe('');
    expect(previewBindings(missing, { product, settings })).toBe('');
  });
});

describe('catalog texts that mix copy with tokens', () => {
  const TOKEN = /\{[a-zA-Z]+\}/g;
  const labels = TEMPLATES.flatMap((template) => {
    const size = getLabelSize(template.defaultSizeId);
    if (!size) throw new Error(`Unknown size ${template.defaultSizeId}`);
    return template.themes.map((theme) =>
      instantiateTemplate({
        template,
        themeId: theme.id,
        size: {
          widthMm: size.widthMm,
          heightMm: size.heightMm,
          sizeId: size.id,
        },
      }),
    );
  });
  const mixed = [
    ...new Set(
      labels.flatMap((data) =>
        data.elements.flatMap((element) =>
          element.type === 'text' &&
          usedTokens(element.content).length > 0 &&
          element.content.replace(TOKEN, '').trim() !== ''
            ? [element.content]
            : [],
        ),
      ),
    ),
  ];

  it('covers the offer, saving and store lines', () => {
    expect(mixed).toEqual(
      expect.arrayContaining([
        'Offer ends {validUntil}',
        'Ends {validUntil} · While stocks last',
        'YOU SAVE {save}',
        'AVAILABLE IN {sizes}',
        'العرض ساري حتى {validUntil}',
      ]),
    );
  });

  it('never print their copy without a value', () => {
    const ctx = {
      product: { id: 'p', name: 'Rice', price: 4999 },
      settings: { ...settings, storeName: '' },
    };
    for (const content of mixed) {
      const empty = usedTokens(content).every((token) => resolveBindings(`{${token}}`, ctx) === '');
      const resolved = resolveBindings(content, ctx);
      if (empty) expect(resolved, content).toBe('');
      else expect(resolved.trim(), content).not.toBe(content.replace(TOKEN, '').trim());
    }
  });

  it('drop the offer line on canvas and in exports without an end date', () => {
    const data = labels.find((label) =>
      label.elements.some(
        (element) => element.type === 'text' && element.content === 'Offer ends {validUntil}',
      ),
    );
    const offer = data?.elements.find(
      (element) => element.type === 'text' && element.content === 'Offer ends {validUntil}',
    );
    if (!data || !offer) throw new Error('No template prints the offer line');
    const text = (item: Product | null, preview = false): string | null => {
      const primitive = resolveLabel(data, item, {
        settings,
        measurer: approximateMeasurer,
        preview,
      }).primitives.find((candidate: ResolvedPrimitive) => candidate.elementId === offer.id);
      if (!primitive || primitive.kind !== 'text') return null;
      return primitive.lines.map((line) => line.runs.map((run) => run.text).join('')).join(' ');
    };
    const sale: Product = {
      id: 'p',
      name: 'Rice',
      price: 4999,
      oldPrice: 6999,
    };
    expect(text(sale)).toBeNull();
    expect(text({ ...sale, validUntil: '30 Sep' })).toMatch(/30 sep/i);
    expect(text(null, true)).toMatch(/31 aug|aug 31/i);
  });
});

describe('offer date tokens', () => {
  const today = new Date(2026, 8, 15, 12);
  const offer: Product = {
    id: 'p4',
    name: 'Dates',
    price: 4999,
    validFrom: '2026-09-12',
    validUntil: '2026-09-18',
  };
  const value = (token: string, locale: string, arabicNumerals = false, item: Product = offer) =>
    tokenValue(token, {
      product: item,
      settings: { ...settings, locale },
      arabicNumerals,
      today,
    });

  it('print {validUntil} and {validFrom} as localised dates', () => {
    expect(value('validUntil', 'en-EG')).toMatch(/^(Sep 18|18 Sept?)$/);
    expect(value('validFrom', 'en-EG')).toMatch(/^(Sep 12|12 Sept?)$/);
    expect(value('validUntil', 'ar-EG', true)).toBe('١٨ سبتمبر');
    expect(value('validFrom', 'ar-EG', true)).toBe('١٢ سبتمبر');
    expect(value('validUntil', 'ar-SA', true)).toBe('١٨ سبتمبر');
    expect(value('validUntil', 'ar-SA')).toMatch(/^(Sep 18|18 Sept?)$/);
    expect(value('validUntil', 'de-DE')).toMatch(/^18\. Sept?\.$/);
    expect(value('validFrom', 'de-DE')).toMatch(/^12\. Sept?\.$/);
  });

  it('print legacy free text unchanged', () => {
    const legacy = { ...offer, validFrom: undefined, validUntil: '31 Aug' };
    expect(value('validUntil', 'ar-EG', true, legacy)).toBe('31 Aug');
    expect(value('validFrom', 'ar-EG', true, legacy)).toBe('');
    expect(
      resolveBindings('العرض ساري حتى {validUntil}', {
        product: { ...offer, validUntil: 'نهاية الأسبوع' },
        settings,
        arabicNumerals: true,
        today,
      }),
    ).toBe('العرض ساري حتى نهاية الأسبوع');
  });

  it('print {offerPeriod} for the whole window', () => {
    expect(value('offerPeriod', 'ar-EG', true)).toBe('١٢–١٨ سبتمبر');
    expect(value('offerPeriod', 'ar-SA', true)).toBe('١٢–١٨ سبتمبر');
    expect(value('offerPeriod', 'de-DE')).toMatch(/^12\.–18\. Sept?\.$/);
    expect(value('offerPeriod', 'en-EG')).toMatch(/^(Sep 12 – 18|12 – 18 Sept?|12–18 Sept?)$/);
    const longer = { ...offer, validUntil: '2026-10-03' };
    expect(value('offerPeriod', 'ar-EG', true, longer)).toBe('١٢ سبتمبر – ٣ أكتوبر');
    expect(value('offerPeriod', 'en-EG', false, longer)).toMatch(
      /^(Sep 12 – Oct 3|12 Sept? – 3 Oct)$/,
    );
  });

  it('print {offerPeriod} from one end, and nothing without dates', () => {
    const from = { ...offer, validUntil: undefined };
    const until = { ...offer, validFrom: undefined };
    const none = { ...offer, validFrom: undefined, validUntil: undefined };
    expect(value('offerPeriod', 'ar-EG', true, from)).toBe('من ١٢ سبتمبر');
    expect(value('offerPeriod', 'ar-EG', true, until)).toBe('حتى ١٨ سبتمبر');
    expect(value('offerPeriod', 'en-EG', false, until)).toMatch(/^Until /);
    expect(value('offerPeriod', 'de-DE', false, from)).toMatch(/^Ab 12\./);
    expect(
      resolveBindings('Offer {offerPeriod}', {
        product: none,
        settings,
        today,
      }),
    ).toBe('');
  });

  it('count {daysLeft} in whole days and never below zero', () => {
    expect(value('daysLeft', 'en-EG')).toBe('3');
    expect(value('daysLeft', 'ar-EG', true)).toBe('٣');
    expect(value('daysLeft', 'de-DE')).toBe('3');
    const lastDay = { ...offer, validUntil: '2026-09-15' };
    const ended = { ...offer, validUntil: '2026-09-01' };
    const far = { ...offer, validUntil: '2026-12-25' };
    expect(value('daysLeft', 'en-EG', false, lastDay)).toBe('0');
    expect(value('daysLeft', 'en-EG', false, ended)).toBe('0');
    expect(value('daysLeft', 'ar-SA', true, far)).toBe('١٠١');
    expect(value('daysLeft', 'en-EG', false, { ...offer, validUntil: 'Friday' })).toBe('');
    expect(value('daysLeft', 'en-EG', false, { ...offer, validUntil: undefined })).toBe('');
  });

  it('count {daysLeft} from the injected day', () => {
    const ctx = { product: offer, settings };
    expect(tokenValue('daysLeft', { ...ctx, today: new Date(2026, 8, 17, 8) })).toBe('1');
    expect(tokenValue('daysLeft', { ...ctx, today: new Date(2026, 8, 1, 23) })).toBe('17');
  });

  it('print {validUntilHijri} on the Umm al-Qura calendar', () => {
    expect(value('validUntilHijri', 'ar-SA', true)).toBe('٧ ربيع الآخر ١٤٤٨ هـ');
    expect(value('validUntilHijri', 'ar-EG', true)).toBe('٧ ربيع الآخر ١٤٤٨ هـ');
    expect(value('validUntilHijri', 'en-EG')).toMatch(/\b7\b.*1448 AH/);
    expect(value('validUntilHijri', 'de-DE')).toMatch(/^7\. .*1448/);
    expect(
      resolveBindings('ينتهي {validUntilHijri}', {
        product: { ...offer, validUntil: undefined },
        settings,
        arabicNumerals: true,
        today,
      }),
    ).toBe('');
  });

  it('print {date} for the injected day', () => {
    expect(
      tokenValue('date', {
        product: null,
        settings: { ...settings, locale: 'ar-EG' },
        arabicNumerals: true,
        today: new Date(2027, 0, 3, 9),
      }),
    ).toBe('٣ يناير ٢٠٢٧');
  });

  it('add the year when the offer is not in the current year', () => {
    const next = {
      ...offer,
      validFrom: '2026-12-28',
      validUntil: '2027-01-03',
    };
    expect(value('validUntil', 'ar-EG', true, next)).toBe('٣ يناير ٢٠٢٧');
    expect(value('offerPeriod', 'ar-EG', true, next)).toBe('٢٨ ديسمبر ٢٠٢٦ – ٣ يناير ٢٠٢٧');
  });

  it('are listed for the token picker and count as product fields', () => {
    expect(usedTokens('{validFrom} {offerPeriod} {daysLeft} {validUntilHijri}')).toEqual([
      'validFrom',
      'offerPeriod',
      'daysLeft',
      'validUntilHijri',
    ]);
  });

  it('show localised samples in previews without a product', () => {
    const preview = (content: string, locale: string, arabicNumerals = false) =>
      previewBindings(content, {
        product: null,
        settings: { ...settings, locale },
        arabicNumerals,
        today,
      });
    expect(preview('{offerPeriod}', 'ar-EG', true)).toBe('٢٥–٣١ أغسطس');
    expect(preview('{validFrom}', 'ar-EG', true)).toBe('٢٥ أغسطس');
    expect(preview('{daysLeft}', 'ar-EG', true)).toBe('٣');
    expect(preview('{daysLeft}', 'en-EG')).toBe('3');
    expect(preview('{validUntilHijri}', 'ar-SA', true)).toMatch(/١٤٤٨ هـ$/);
    expect(preview('{offerPeriod}', 'de-DE')).toMatch(/^25\.–31\. Aug\.$/);
  });

  it('reach the canvas and exports through resolveLabel', () => {
    const data = instantiateTemplate({
      template: TEMPLATES[0]!,
      themeId: TEMPLATES[0]!.themes[0]!.id,
      size: { widthMm: 80, heightMm: 50, sizeId: null },
    });
    const label = {
      ...data,
      elements: [
        {
          ...data.elements.find((element) => element.type === 'text')!,
          id: 'days',
          content: 'باقي {daysLeft} أيام',
          hidden: false,
        },
      ],
    } as typeof data;
    const primitive = resolveLabel(label, offer, {
      settings,
      measurer: approximateMeasurer,
      today: new Date(2026, 8, 16, 10),
    }).primitives.find((candidate) => candidate.elementId === 'days');
    if (!primitive || primitive.kind !== 'text') throw new Error('No text primitive');
    expect(primitive.lines.map((line) => line.runs.map((run) => run.text).join(''))).toEqual([
      'باقي ٢ أيام',
    ]);
    expect(primitive.fontToken).toBe('cairo');
  });
});

describe('token modifiers', () => {
  const today = new Date(2026, 8, 15, 12);
  const offer: Product = {
    ...product,
    brand: 'sunrise foods',
    origin: 'مصر',
    validFrom: '2026-09-12',
    validUntil: '2026-09-18',
  };
  const ctx = { product: offer, settings, today };
  const arabicCtx = { ...ctx, arabicNumerals: true };

  it('run each modifier through the resolver', () => {
    expect(resolveBindings('{name|upper}', ctx)).toBe('BASMATI RICE 1KG');
    expect(resolveBindings('{name|lower}', ctx)).toBe('basmati rice 1kg');
    expect(resolveBindings('{brand|title}', ctx)).toBe('Sunrise Foods');
    expect(resolveBindings('{name|truncate:7}', ctx)).toBe('Basmati…');
    expect(resolveBindings('{note|default:Limit 4}', ctx)).toBe('Limit 4');
    expect(resolveBindings('{brand|prefix:By }', ctx)).toBe('By sunrise foods');
    expect(resolveBindings('{sku|suffix: ·}', ctx)).toBe('SKU-1 ·');
    expect(resolveBindings('{barcode|digits:arabic}', ctx)).toBe('٦٢٢١٠٣١٤٩٢١٠٥');
    expect(resolveBindings('{price|digits:latin}', arabicCtx)).toBe('89.99 ج.م');
    expect(resolveBindings('{validUntil|plusDays:7}', ctx)).toMatch(/^(Sep 25|25 Sept?)$/);
  });

  it('chain modifiers left to right', () => {
    expect(resolveBindings('{name|truncate:7|upper}', ctx)).toBe('BASMATI…');
    expect(resolveBindings('{brand|title|suffix: ®}', ctx)).toBe('Sunrise Foods ®');
    expect(resolveBindings('{note|default:ask staff|upper}', ctx)).toBe('ASK STAFF');
    expect(resolveBindings('{note|prefix:Note: |default:—}', ctx)).toBe('—');
  });

  it('leave unknown modifiers and malformed arguments without effect', () => {
    expect(resolveBindings('{name|uper}', ctx)).toBe('Basmati Rice 1kg');
    expect(resolveBindings('{name|truncate:many}', ctx)).toBe('Basmati Rice 1kg');
    expect(resolveBindings('{name|digits}|upper', ctx)).toBe('Basmati Rice 1kg|upper');
    expect(resolveBindings('{name|plusDays:3}', ctx)).toBe('Basmati Rice 1kg');
    expect(resolveBindings('{nope|upper}', ctx)).toBe('{nope|upper}');
  });

  it('stop an argument at a pipe, a brace or a line break', () => {
    expect(resolveBindings('{brand|suffix: | }', ctx)).toBe('sunrise foods ');
    expect(modifierIssues('{brand|suffix: | }')).toEqual(['An empty modifier is ignored.']);
    expect(resolveBindings('{brand|suffix:a\nb}', ctx)).toBe('{brand|suffix:a\nb}');
    expect(resolveBindings('{name|upper} | {sku|lower}', ctx)).toBe('BASMATI RICE 1KG | sku-1');
  });

  it('ignore a braced argument and say so, printing the rest of the line', () => {
    expect(resolveBindings('Brand: {brand|prefix:{sku}}', ctx)).toBe('Brand: sunrise foods');
    expect(modifierIssues('Brand: {brand|prefix:{sku}}')).toEqual([
      '“prefix:{sku}” cannot use { or }, so it is ignored.',
    ]);
    expect(usedTokens('Brand: {brand|prefix:{sku}}')).toEqual(['brand']);

    // The whole chain is one token, so an empty field no longer leaves a
    // half-token behind that blanked the line with it.
    const bare = { product: { id: 'p9', name: 'Rice', price: 100 }, settings };
    expect(resolveBindings('Brand: {name|default:{brand}}', bare)).toBe('Brand: Rice');
    expect(modifierIssues('Brand: {name|default:{brand}}')).toEqual([
      '“default:{brand}” cannot use { or }, so it is ignored.',
    ]);
  });

  it('count a default as printed but not a prefix or suffix', () => {
    const bare = { product: { id: 'p5', name: 'Rice', price: 100 }, settings };
    expect(resolveBindings('Offer ends {validUntil|default:soon}', bare)).toBe('Offer ends soon');
    expect(resolveBindings('Offer ends {validUntil|prefix:on |suffix:!}', bare)).toBe('');
    expect(resolveBindings('{brand|suffix: · }{origin|prefix:from }', bare)).toBe('');
    expect(resolveBindings('Made in {origin|default:Egypt|upper}', bare)).toBe('Made in EGYPT');
  });

  it('take arguments with spaces and Arabic text in RTL copy', () => {
    expect(resolveBindings('{origin|prefix:بلد المنشأ: }', arabicCtx)).toBe('بلد المنشأ: مصر');
    expect(resolveBindings('{note|default:حتى نفاد الكمية}', arabicCtx)).toBe('حتى نفاد الكمية');
    expect(resolveBindings('السعر {price|suffix: فقط}', arabicCtx)).toBe('السعر ٨٩٫٩٩ ج.م فقط');
    expect(resolveBindings('{nameAr|truncate:3}', arabicCtx)).toBe('أرز…');
    expect(resolveBindings('باقي {daysLeft|digits:latin} أيام', arabicCtx)).toBe('باقي 3 أيام');
    expect(resolveBindings('ينتهي {validUntil|plusDays:2}', arabicCtx)).toBe('ينتهي ٢٠ سبتمبر');
  });

  it('move every date token with plusDays', () => {
    const date = (content: string, item: Product | null = offer) =>
      resolveBindings(content, {
        product: item,
        settings: { ...settings, locale: 'ar-EG' },
        arabicNumerals: true,
        today,
      });
    expect(date('{validFrom|plusDays:7}')).toBe('١٩ سبتمبر');
    expect(date('{validUntil|plusDays:-8}')).toBe('١٠ سبتمبر');
    expect(date('{offerPeriod|plusDays:7}')).toBe('١٩–٢٥ سبتمبر');
    expect(date('{daysLeft|plusDays:7}')).toBe('١٠');
    expect(date('{daysLeft|plusDays:-30}')).toBe('٠');
    expect(date('{validUntilHijri|plusDays:1}')).toBe('٨ ربيع الآخر ١٤٤٨ هـ');
    expect(date('{date|plusDays:7}', null)).toBe('٢٢ سبتمبر ٢٠٢٦');
    expect(date('{date|plusDays:7|plusDays:7}', null)).toBe('٢٩ سبتمبر ٢٠٢٦');
    expect(date('{validUntil|plusDays:104}')).toBe('٣١ ديسمبر');
    expect(date('{validUntil|plusDays:105}')).toBe('١ يناير ٢٠٢٧');
  });

  it('apply plusDays to the date wherever it sits in the chain', () => {
    expect(resolveBindings('{validUntil|upper|plusDays:7}', ctx)).toMatch(/^(SEP 25|25 SEPT?)$/);
  });

  it('leave free-text dates unshifted', () => {
    const legacy = { ...offer, validUntil: 'End of month' };
    expect(
      resolveBindings('{validUntil|plusDays:7|upper}', {
        ...ctx,
        product: legacy,
      }),
    ).toBe('END OF MONTH');
    expect(
      resolveBindings('{daysLeft|plusDays:7|default:–}', {
        ...ctx,
        product: legacy,
      }),
    ).toBe('–');
  });

  it('keep the text the same for canvas, SVG, PDF and PNG', () => {
    const data = instantiateTemplate({
      template: TEMPLATES[0]!,
      themeId: TEMPLATES[0]!.themes[0]!.id,
      size: { widthMm: 80, heightMm: 50, sizeId: null },
    });
    const base = data.elements.find((element) => element.type === 'text')!;
    const label = {
      ...data,
      elements: [
        {
          ...base,
          id: 'latin',
          content: '{brand|title|prefix:By }',
          hidden: false,
        },
        {
          ...base,
          id: 'arabic',
          frame: { ...base.frame, yMm: base.frame.yMm + 12 },
          content: '{nameAr|suffix: الفاخر} {price|digits:latin}',
          hidden: false,
        },
      ],
    } as typeof data;
    const resolved = resolveLabel(label, offer, {
      settings,
      measurer: approximateMeasurer,
      today,
    });
    const text = (id: string) => {
      const primitive = resolved.primitives.find((candidate) => candidate.elementId === id);
      if (!primitive || primitive.kind !== 'text') throw new Error(`No text primitive for ${id}`);
      return primitive;
    };
    const joined = (id: string) =>
      text(id)
        .lines.map((line) => line.runs.map((run) => run.text).join(''))
        .join(' ');
    expect(joined('latin').toLocaleLowerCase()).toBe('by sunrise foods');
    expect(joined('arabic')).toBe('أرز بسمتي الفاخر 89.99 ج.م');
    expect(text('arabic').rtl).toBe(true);
    expect(text('arabic').fontToken).toBe('cairo');
    const svg = labelToSvg(resolved);
    expect(svg).toContain('الفاخر');
    expect(svg).toContain('89.99');
    expect(svg).not.toContain('{');
  });

  it('apply modifiers to preview samples', () => {
    const preview = { product: null, settings, today };
    expect(previewBindings('{name|upper|truncate:7}', preview)).toBe('BASMATI…');
    expect(previewBindings('{validUntil|plusDays:1}', preview)).toMatch(/^(Sep 1|1 Sept?)$/);
    expect(previewBindings('{daysLeft|plusDays:4}', preview)).toBe('7');
    expect(previewBindings('{price|digits:arabic}', preview).startsWith('E£')).toBe(true);
    expect(previewBindings('{nope|upper}', preview)).toBe('{nope|upper}');
  });

  it('show samples in previews when only a default would print', () => {
    const preview = { product: null, settings: { ...settings, storeName: '' } };
    expect(resolvePreviewBindings('{name} {brand|default:Generic}', preview)).toBe(
      'Basmati Rice 1kg Sunrise',
    );
    expect(resolvePreviewBindings('{brand|default:Generic}', preview)).toBe('Sunrise');
    expect(resolvePreviewBindings('{name|upper}', { product: offer, settings })).toBe(
      'BASMATI RICE 1KG',
    );
    expect(resolvePreviewBindings('Just copy', preview)).toBe('Just copy');
    expect(resolvePreviewBindings('{nope|upper}', preview)).toBe('{nope|upper}');
  });

  it('render the gallery preview with modifiers on the canvas path', () => {
    const data = instantiateTemplate({
      template: TEMPLATES[0]!,
      themeId: TEMPLATES[0]!.themes[0]!.id,
      size: { widthMm: 80, heightMm: 50, sizeId: null },
    });
    const base = data.elements.find((element) => element.type === 'text')!;
    const label = {
      ...data,
      elements: [{ ...base, id: 'p', content: '{name|upper}', hidden: false }],
    } as typeof data;
    const primitive = resolveLabel(label, null, {
      settings,
      measurer: approximateMeasurer,
      preview: true,
    }).primitives.find((candidate) => candidate.elementId === 'p');
    if (!primitive || primitive.kind !== 'text') throw new Error('No text primitive');
    expect(primitive.lines.map((line) => line.runs.map((run) => run.text).join(''))).toEqual([
      'BASMATI RICE 1KG',
    ]);
  });

  it('list tokens without their modifiers', () => {
    expect(usedTokens('{name|upper} {nameAr|truncate:5} {store|default:—} {x|y}')).toEqual([
      'name',
      'nameAr',
      'store',
    ]);
    expect(tokenRanges('Hi {name|upper}!')).toEqual([
      {
        token: 'name',
        start: 3,
        end: 15,
        modifiers: [{ name: 'upper' }],
      },
    ]);
  });

  it('report ignored modifiers once each', () => {
    expect(modifierIssues('{name|upper} {price|truncate:10}')).toEqual([]);
    expect(modifierIssues('{name|uper} {brand|uper} {name|plusDays:2} {nope|zzz}')).toEqual([
      '“uper” is not a modifier, so it is ignored.',
      '“plusDays” only moves date fields.',
    ]);
    expect(modifierIssues('{validUntil|plusDays:2}')).toEqual([]);
  });
});

describe('project variables', () => {
  const variables = [
    { key: 'campaign', value: 'Ramadan Deals' },
    { key: 'hotline', value: '19999' },
    { key: 'branch_2', value: 'Maadi' },
    { key: 'empty', value: ' ' },
  ];
  const ctx = { product, settings: { ...settings, variables } };

  it('resolve with or without a product', () => {
    expect(resolveBindings('{campaign}', ctx)).toBe('Ramadan Deals');
    expect(resolveBindings('Call {hotline} · {branch_2}', ctx)).toBe('Call 19999 · Maadi');
    expect(tokenValue('hotline', { ...ctx, product: null })).toBe('19999');
    expect(resolveBindings('{name} at {branch_2}', { ...ctx, product: null })).toBe(' at Maadi');
  });

  it('take token modifiers', () => {
    expect(resolveBindings('{campaign|upper}', ctx)).toBe('RAMADAN DEALS');
    expect(resolveBindings('{campaign|truncate:7|suffix:!}', ctx)).toBe('Ramadan…!');
    expect(resolveBindings('{hotline|prefix:Call |digits:arabic}', ctx)).toBe('Call ١٩٩٩٩');
    expect(resolveBindings('{empty|default:Soon}', ctx)).toBe('Soon');
    expect(modifierIssues('{campaign|plusDays:2}', variables)).toEqual([
      '“plusDays” only moves date fields.',
    ]);
    expect(resolveBindings('{campaign|plusDays:2}', ctx)).toBe('Ramadan Deals');
  });

  it('blank a line whose only variables are empty', () => {
    expect(resolveBindings('Ask about {empty}', ctx)).toBe('');
    expect(resolveBindings('{empty} {hotline}', ctx)).toBe('  19999');
  });

  it('leave undefined or differently capitalised names as typed', () => {
    expect(resolveBindings('Ask {promo}', ctx)).toBe('Ask {promo}');
    expect(resolveBindings('{Campaign}', ctx)).toBe('{Campaign}');
    expect(resolveBindings('{campaign}', { product, settings })).toBe('{campaign}');
  });

  it('never expand tokens inside a value, and built-ins win a clash', () => {
    const tricky = {
      product,
      settings: {
        ...settings,
        variables: [
          { key: 'slogan', value: '{name} {price}' },
          { key: 'name', value: 'shadowed' },
        ],
      },
    };
    expect(resolveBindings('{slogan}', tricky)).toBe('{name} {price}');
    expect(resolveBindings('{name}', tricky)).toBe('Basmati Rice 1kg');
  });

  it('are listed and located only when variables are given', () => {
    expect(usedTokens('{campaign} {name} {promo}')).toEqual(['name']);
    expect(usedTokens('{campaign|upper} {name} {promo}', variables)).toEqual(['campaign', 'name']);
    expect(tokenRanges('Hi {branch_2|upper}', variables)).toEqual([
      { token: 'branch_2', start: 3, end: 19, modifiers: [{ name: 'upper' }] },
    ]);
    expect(unknownTokens('{campaign} {promo|upper} {name} {x}', variables)).toEqual(['promo', 'x']);
    expect(variableTokens(variables.slice(0, 1))).toEqual([
      {
        id: 'campaign',
        label: 'campaign',
        example: 'Ramadan Deals',
        group: 'variable',
      },
    ]);
    expect(variableTokens(undefined)).toEqual([]);
  });

  it('rename in content without touching longer names', () => {
    expect(
      renameToken(
        '{campaign} {campaign|upper|suffix: !} {campaignName} {name}',
        'campaign',
        'promo',
      ),
    ).toBe('{promo} {promo|upper|suffix: !} {campaignName} {name}');
    expect(renameToken('No tokens', 'campaign', 'promo')).toBe('No tokens');
  });

  it('fill template previews with the value, or the name when empty', () => {
    const preview = { product: null, settings: { ...settings, variables } };
    expect(previewBindings('{campaign} · {empty}', preview)).toBe('Ramadan Deals · empty');
    expect(resolvePreviewBindings('{campaign}', preview)).toBe('Ramadan Deals');
    expect(resolvePreviewBindings('{empty|upper}', preview)).toBe('EMPTY');
  });

  it('print the same text on the canvas path and in SVG exports', () => {
    const data = instantiateTemplate({
      template: TEMPLATES[0]!,
      themeId: TEMPLATES[0]!.themes[0]!.id,
      size: { widthMm: 80, heightMm: 50, sizeId: null },
    });
    const base = data.elements.find((element) => element.type === 'text')!;
    const label = {
      ...data,
      elements: [
        {
          ...base,
          id: 'v',
          content: '{hotline|prefix:Call }',
          hidden: false,
          style: { ...base.style, uppercase: false },
        },
      ],
    } as typeof data;
    const resolved = resolveLabel(label, product, {
      settings: { ...settings, variables },
      measurer: approximateMeasurer,
    });
    const primitive = resolved.primitives.find((candidate) => candidate.elementId === 'v');
    if (!primitive || primitive.kind !== 'text') throw new Error('No text primitive');
    expect(primitive.lines.map((line) => line.runs.map((run) => run.text).join(''))).toEqual([
      'Call 19999',
    ]);
    const svg = labelToSvg(resolved);
    expect(svg).toContain('Call 19999');
    expect(svg).not.toContain('{');
  });
});

describe('catalog templates', () => {
  it('use no token that is neither built-in nor a variable', () => {
    const unknown = TEMPLATES.flatMap((template) =>
      template.themes.flatMap((theme) =>
        instantiateTemplate({
          template,
          themeId: theme.id,
          size: { widthMm: 80, heightMm: 50, sizeId: null },
        }).elements.flatMap((element) =>
          element.type === 'text' ? unknownTokens(element.content) : [],
        ),
      ),
    );
    expect(unknown).toEqual([]);
  });
});

describe('VAT tokens', () => {
  const gulf: ProjectSettings = {
    ...settings,
    currency: 'SAR',
    locale: 'en-US',
    vatRate: 15,
    taxIncludedNote: 'Prices include VAT',
  };
  const juice: Product = { id: 'j', name: 'Juice', price: 11500 };

  it('prints the note, the rate and the breakdown of the inclusive price', () => {
    const ctx = { product: juice, settings: gulf };
    expect(resolveBindings('{vatNote}', ctx)).toBe('Prices include VAT');
    expect(resolveBindings('VAT {vatRate}', ctx)).toBe('VAT 15%');
    expect(resolveBindings('{priceExVat}', ctx)).toBe('SR 100.00');
    expect(resolveBindings('{vatAmount}', ctx)).toBe('SR 15.00');
    expect(resolveBindings('{price}', ctx)).toBe('SR 115.00');
  });

  it('uses Arabic numerals and places the symbol after in Arabic copy', () => {
    const ctx = { product: juice, settings: gulf, arabicNumerals: true };
    expect(resolveBindings('شامل ضريبة {vatRate}', ctx)).toBe('شامل ضريبة ١٥٪');
    expect(resolveBindings('{priceExVat}', ctx)).toBe('١٠٠٫٠٠ ر.س');
    expect(resolveBindings('{vatAmount}', ctx)).toBe('١٥٫٠٠ ر.س');
  });

  it('splits the charged price after the charm ending', () => {
    const ctx = {
      product: { ...juice, price: 11420 },
      settings: { ...gulf, charmEnding: '0.99' as const },
    };
    expect(resolveBindings('{price}', ctx)).toBe('SR 114.99');
    expect(resolveBindings('{priceExVat} + {vatAmount}', ctx)).toBe('SR 99.99 + SR 15.00');
  });

  it('splits three-decimal prices in their own minor units', () => {
    const ctx = {
      product: { ...juice, price: 12345 },
      settings: { ...gulf, currency: 'BHD' as const, vatRate: 10 },
    };
    expect(resolveBindings('{priceExVat} / {vatAmount}', ctx)).toBe('BD 11.223 / BD 1.122');
    expect(resolveBindings('{vatRate}', ctx)).toBe('10%');
  });

  it('prints a 0% rate with no tax', () => {
    const ctx = { product: juice, settings: { ...gulf, vatRate: 0 } };
    expect(resolveBindings('{vatRate}', ctx)).toBe('0%');
    expect(resolveBindings('{priceExVat}', ctx)).toBe('SR 115.00');
    expect(resolveBindings('{vatAmount}', ctx)).toBe('SR 0.00');
  });

  it('blanks the VAT copy when no rate or note is set', () => {
    const ctx = {
      product: juice,
      settings: { ...gulf, vatRate: undefined, taxIncludedNote: undefined },
    };
    expect(resolveBindings('{vatNote}', ctx)).toBe('');
    expect(resolveBindings('{vatRate}', ctx)).toBe('');
    expect(resolveBindings('Before VAT: {priceExVat}', ctx)).toBe('');
    expect(resolveBindings('VAT {vatAmount}', ctx)).toBe('');
    expect(
      resolveBindings('{vatNote}', {
        product: null,
        settings: { ...gulf, taxIncludedNote: '   ' },
      }),
    ).toBe('');
  });

  it('needs a product for the amounts but not for the note or rate', () => {
    const ctx = { product: null, settings: gulf };
    expect(resolveBindings('{vatNote} {vatRate}', ctx)).toBe('Prices include VAT 15%');
    expect(resolveBindings('{priceExVat}', ctx)).toBe('');
  });

  it('recognises the tokens and previews them with samples', () => {
    expect(usedTokens('{vatNote} {vatRate} {priceExVat} {vatAmount}')).toEqual([
      'vatNote',
      'vatRate',
      'priceExVat',
      'vatAmount',
    ]);
    const blank = { product: null, settings };
    expect(previewBindings('{priceExVat} + {vatAmount}', blank)).toBe('E£ 43.47 + E£ 6.52');
    expect(previewBindings('{vatRate}', blank)).toBe('15%');
    expect(
      previewBindings('{priceExVat} + {vatAmount}', {
        product: null,
        settings: { ...settings, currency: 'KWD', vatRate: 10 },
      }),
    ).toBe('KD 45.445 + KD 4.545');
  });
});

describe("the field picker's examples", () => {
  const token = (id: string) => {
    const entry = BINDING_TOKENS.find((candidate) => candidate.id === id);
    if (!entry) throw new Error(`No ${id} token`);
    return entry;
  };

  const tea: Product = {
    id: 'tea',
    name: 'Tea Bags 100s',
    price: 9900,
    oldPrice: 12500,
    sku: 'SKU-TEA',
  };

  it('quote the bound product and the project settings', () => {
    const ctx = { product: tea, settings: { ...settings, vatRate: 14 } };
    expect(tokenExample(token('name'), ctx)).toBe('Tea Bags 100s');
    expect(tokenExample(token('sku'), ctx)).toBe('SKU-TEA');
    expect(tokenExample(token('price'), ctx)).toBe('E£ 99.00');
    expect(tokenExample(token('oldPrice'), ctx)).toBe('E£ 125.00');
    expect(tokenExample(token('save'), ctx)).toBe('E£ 26.00');
    expect(tokenExample(token('vatRate'), ctx)).toBe('14%');
    expect(tokenExample(token('store'), ctx)).toBe('Nile Market');
  });

  it('say nothing rather than name a value the tag will not print', () => {
    const ctx = {
      product: tea,
      settings: { ...settings, storeName: '', vatRate: undefined },
    };
    expect(tokenExample(token('brand'), ctx)).toBe('');
    expect(
      tokenExample(token('pctOff'), {
        ...ctx,
        product: { ...tea, oldPrice: undefined },
      }),
    ).toBe('');
    expect(tokenExample(token('store'), ctx)).toBe('');
    expect(tokenExample(token('vatRate'), ctx)).toBe('');
    // Store and date fields answer for the project, bound product or not.
    expect(
      tokenExample(token('store'), {
        product: null,
        settings: { ...settings, storeName: '' },
      }),
    ).toBe('');
  });

  it('fall back to the sample only while nothing is bound', () => {
    const unbound = { product: null, settings };
    expect(tokenExample(token('name'), unbound)).toBe('Basmati Rice 1kg');
    expect(tokenExample(token('price'), unbound)).toBe('E£ 49.99');
    expect(tokenExample(token('store'), unbound)).toBe('Nile Market');
  });

  it("follow the element's numerals, as the canvas does", () => {
    const arabic = {
      product: tea,
      settings,
      arabicNumerals: true,
    };
    expect(tokenExample(token('price'), arabic)).toBe('٩٩٫٠٠ ج.م');
  });
});
