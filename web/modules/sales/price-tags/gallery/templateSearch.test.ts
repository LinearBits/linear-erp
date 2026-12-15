import { describe, expect, it } from 'vitest';
import {
  isArabicTemplate,
  matchesTemplateQuery,
  normalizeTemplateSearchText,
} from './templateSearch';

const searchableTemplate = {
  id: 'souq-savings-poster',
  name: 'إعــلان التَّوفير',
  description: 'عروض أَسواق الرِّباط اليومية',
  bestFor: 'متاجر البَقّالة العربية',
  tags: ['رَمَضان', 'خصومات', 'grocery'],
  themes: [{ name: 'الذَّهبي الفاخر' }, { name: 'Emerald Green' }],
};

describe('normalizeTemplateSearchText', () => {
  it('removes Arabic diacritics and tatweel and normalizes alef variants', () => {
    expect(normalizeTemplateSearchText('إِعْــلَان آلأَسْوَاق')).toBe('اعلان الاسواق');
  });
});

describe('matchesTemplateQuery', () => {
  it.each(['اعلان', 'اسواق', 'البقالة', 'رمضان', 'الذهبي', 'emerald'])(
    'finds %s across all searchable template metadata',
    (query) => {
      expect(matchesTemplateQuery(searchableTemplate, query)).toBe(true);
    },
  );

  it('matches multi-word queries across separate metadata fields', () => {
    expect(matchesTemplateQuery(searchableTemplate, 'اعلان ذهبي')).toBe(true);
  });

  it('folds ta marbuta and alef maqsura so either spelling matches', () => {
    const friday = {
      ...searchableTemplate,
      name: 'الجمعة البيضاء',
      description: 'عروض على مستشفى الأسعار',
    };
    expect(matchesTemplateQuery(friday, 'الجمعه البيضاء')).toBe(true);
    expect(matchesTemplateQuery(friday, 'مستشفي')).toBe(true);
    expect(normalizeTemplateSearchText('مدرسة على')).toBe('مدرسه علي');
  });

  it('finds a template by the words of its id', () => {
    const hangTag = {
      ...searchableTemplate,
      id: 'hangtag-classic',
      name: 'Hang Tag Classic',
    };
    expect(matchesTemplateQuery(hangTag, 'hangtag')).toBe(true);
    expect(matchesTemplateQuery(searchableTemplate, 'souq poster')).toBe(true);
  });

  it('finds Arabic templates by the English and Arabic language names', () => {
    const rtl = { ...searchableTemplate, tags: ['رمضان'], rtl: true };
    expect(matchesTemplateQuery(rtl, 'arabic')).toBe(true);
    expect(matchesTemplateQuery(rtl, 'عربي')).toBe(true);
    expect(matchesTemplateQuery({ ...searchableTemplate, tags: [] }, 'arabic')).toBe(false);
  });

  it('rejects unrelated queries', () => {
    expect(matchesTemplateQuery(searchableTemplate, 'ملابس أطفال')).toBe(false);
  });
});

describe('isArabicTemplate', () => {
  it('recognizes RTL, Arabic locale, and Arabic-tagged templates', () => {
    expect(isArabicTemplate({ rtl: true, tags: [] })).toBe(true);
    expect(
      isArabicTemplate({
        tags: [],
        defaults: {
          locale: 'ar-MA',
          currency: 'MAD',
          product: {
            name: 'زيت زيتون',
            price: 10,
            packQty: 1,
            unit: 'pc',
          },
        },
      }),
    ).toBe(true);
    expect(isArabicTemplate({ tags: ['Arabic'] })).toBe(true);
  });
});
