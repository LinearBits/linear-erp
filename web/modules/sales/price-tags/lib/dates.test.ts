import { afterEach, describe, expect, it, vi } from 'vitest';
import {
  addDays,
  daysUntil,
  formatHijriDate,
  formatOfferDate,
  formatOfferPeriod,
  formatToday,
  isIsoDay,
  isoDay,
  isPastIsoDay,
  parseDateText,
  parseIsoDay,
  writesMonthFirst,
} from './dates';

const today = new Date(2026, 8, 15, 12);
const latin = { today };
const arabic = { today, arabic: true };

describe('ISO days', () => {
  it('accept only real yyyy-mm-dd days', () => {
    expect(parseIsoDay('2026-09-18')?.toISOString()).toBe('2026-09-18T00:00:00.000Z');
    expect(parseIsoDay(' 2026-09-18 ')).not.toBeNull();
    expect(isIsoDay('2028-02-29')).toBe(true);
    expect(isIsoDay('2026-02-29')).toBe(false);
    expect(isIsoDay('2026-13-01')).toBe(false);
    expect(isIsoDay('2026-9-18')).toBe(false);
    expect(isIsoDay('31 Aug')).toBe(false);
    expect(isIsoDay(undefined)).toBe(false);
  });

  it('write a local calendar day', () => {
    expect(isoDay(new Date(2026, 0, 5, 23, 59))).toBe('2026-01-05');
  });
});

describe('addDays', () => {
  it('moves an ISO day across months, years and leap days', () => {
    expect(addDays('2026-09-18', 7)).toBe('2026-09-25');
    expect(addDays('2026-09-18', -18)).toBe('2026-08-31');
    expect(addDays('2026-12-28', 7)).toBe('2027-01-04');
    expect(addDays('2028-02-28', 1)).toBe('2028-02-29');
    expect(addDays(' 2026-03-28 ', 2)).toBe('2026-03-30');
  });

  it('returns anything else unchanged', () => {
    expect(addDays('2026-09-18', 0)).toBe('2026-09-18');
    expect(addDays('31 Aug', 7)).toBe('31 Aug');
    expect(addDays(undefined, 7)).toBeUndefined();
    expect(addDays('2026-09-18', 1.5)).toBe('2026-09-18');
    expect(addDays('9999-12-31', 1)).toBe('9999-12-31');
  });
});

describe('parseDateText', () => {
  it('reads year-first and day-first dates with any separator', () => {
    expect(parseDateText('2026-09-18')).toBe('2026-09-18');
    expect(parseDateText('2026/9/8')).toBe('2026-09-08');
    expect(parseDateText('18/09/2026')).toBe('2026-09-18');
    expect(parseDateText('18-09-2026')).toBe('2026-09-18');
    expect(parseDateText('18.09.2026')).toBe('2026-09-18');
    expect(parseDateText('3/10/2026')).toBe('2026-10-03');
    expect(parseDateText('  05.01.2027 ')).toBe('2027-01-05');
  });

  it('reads Arabic-Indic and Persian digits', () => {
    expect(parseDateText('١٨/٠٩/٢٠٢٦')).toBe('2026-09-18');
    expect(parseDateText('۲۰۲۶-۰۹-۱۸')).toBe('2026-09-18');
  });

  it('reads a date that can only be month-first as mm/dd/yyyy', () => {
    expect(parseDateText('09/28/2026')).toBe('2026-09-28');
    expect(parseDateText('04/05/2026')).toBe('2026-05-04');
  });

  it("reads numbers that fit either way in the locale's own order", () => {
    expect(parseDateText('09/10/2026', 'en-US')).toBe('2026-09-10');
    expect(parseDateText('09.10.2026', 'en')).toBe('2026-09-10');
    expect(parseDateText('09/10/2026', 'en-EG')).toBe('2026-10-09');
    expect(parseDateText('09/10/2026', 'ar-EG')).toBe('2026-10-09');
    expect(parseDateText('09/10/2026', 'en-GB')).toBe('2026-10-09');
    expect(parseDateText('09/10/2026')).toBe('2026-10-09');
  });

  it('reads a date that can only be day-first as dd/mm/yyyy in the US', () => {
    expect(parseDateText('28/09/2026', 'en-US')).toBe('2026-09-28');
    expect(parseDateText('2026-09-10', 'en-US')).toBe('2026-09-10');
  });

  it('returns null for text and impossible days', () => {
    expect(parseDateText('31/02/2026', 'en-US')).toBeNull();
    expect(parseDateText('نهاية الأسبوع')).toBeNull();
    expect(parseDateText('31 Aug')).toBeNull();
    expect(parseDateText('31/02/2026')).toBeNull();
    expect(parseDateText('18/09/26')).toBeNull();
    expect(parseDateText('18/09-2026')).toBeNull();
    expect(parseDateText('')).toBeNull();
    expect(parseDateText(undefined)).toBeNull();
  });
});

describe('writesMonthFirst', () => {
  it("follows the region, not ICU's English fallback", () => {
    expect(writesMonthFirst('en-US')).toBe(true);
    expect(writesMonthFirst('es-US')).toBe(true);
    expect(writesMonthFirst('en')).toBe(true);
    expect(writesMonthFirst('en-EG')).toBe(false);
    expect(writesMonthFirst('ar-SA')).toBe(false);
    expect(writesMonthFirst('de-DE')).toBe(false);
    expect(writesMonthFirst('not a locale')).toBe(false);
    expect(writesMonthFirst(undefined)).toBe(false);
  });
});

describe('daysUntil', () => {
  it('counts whole local calendar days', () => {
    expect(daysUntil('2026-09-15', today)).toBe(0);
    expect(daysUntil('2026-09-16', new Date(2026, 8, 15, 23, 59))).toBe(1);
    expect(daysUntil('2026-09-18', new Date(2026, 8, 15, 0, 1))).toBe(3);
    expect(daysUntil('2026-10-15', today)).toBe(30);
    expect(daysUntil('2026-09-10', today)).toBe(-5);
  });

  it('crosses daylight-saving changes without drifting', () => {
    expect(daysUntil('2026-11-02', new Date(2026, 9, 20, 12))).toBe(13);
    expect(daysUntil('2027-03-30', new Date(2027, 2, 20, 12))).toBe(10);
  });

  it('is null for free text', () => {
    expect(daysUntil('Friday', today)).toBeNull();
    expect(daysUntil(undefined, today)).toBeNull();
  });
});

describe('formatOfferDate', () => {
  it('prints Latin text in the project locale', () => {
    expect(formatOfferDate('2026-09-18', 'en-EG', latin)).toMatch(/^(Sep 18|18 Sept?)$/);
    expect(formatOfferDate('2026-09-18', 'en-US', latin)).toBe('Sep 18');
    expect(formatOfferDate('2026-09-18', 'de-DE', latin)).toMatch(/^18\. Sept?\.$/);
  });

  it('prints Arabic text with Arabic month names and digits', () => {
    expect(formatOfferDate('2026-09-18', 'ar-EG', arabic)).toBe('١٨ سبتمبر');
    expect(formatOfferDate('2026-09-18', 'en-EG', arabic)).toBe('١٨ سبتمبر');
    expect(formatOfferDate('2026-09-18', 'ar-SA', arabic)).toBe('١٨ سبتمبر');
  });

  it("keeps an Arabic locale's Latin text in English", () => {
    expect(formatOfferDate('2026-09-18', 'ar-EG', latin)).toMatch(/^(Sep 18|18 Sept?)$/);
  });

  it('stays on the Gregorian calendar in Saudi Arabia', () => {
    expect(formatOfferDate('2026-09-18', 'ar-SA', latin)).not.toMatch(/AH/);
  });

  it('adds the year only when it is not this year', () => {
    expect(formatOfferDate('2027-01-03', 'ar-EG', arabic)).toBe('٣ يناير ٢٠٢٧');
    expect(formatOfferDate('2027-01-03', 'de-DE', latin)).toBe('3. Jan. 2027');
  });

  it('prints free text exactly as typed', () => {
    expect(formatOfferDate('نهاية الأسبوع', 'ar-EG', arabic)).toBe('نهاية الأسبوع');
    expect(formatOfferDate(' 31 Aug ', 'en-EG', latin)).toBe('31 Aug');
    expect(formatOfferDate('2026-02-30', 'en-EG', latin)).toBe('2026-02-30');
    expect(formatOfferDate(undefined, 'en-EG', latin)).toBe('');
  });

  it('falls back to the ISO day when the locale is broken', () => {
    expect(formatOfferDate('2026-09-18', 'not a locale', latin)).toBe('2026-09-18');
    expect(formatOfferDate('2026-09-18', 'not a locale', arabic)).toBe('٢٠٢٦-٠٩-١٨');
  });

  it('uses no thin spaces the label fonts lack', () => {
    for (const locale of ['en-EG', 'ar-EG', 'ar-SA', 'de-DE', 'en-US']) {
      expect(formatOfferDate('2027-01-03', locale, latin)).not.toMatch(/[\u2009\u202f]/);
    }
  });
});

describe('formatOfferPeriod', () => {
  it('joins days in one month', () => {
    expect(formatOfferPeriod('2026-09-12', '2026-09-18', 'ar-EG', arabic)).toBe('١٢–١٨ سبتمبر');
    expect(formatOfferPeriod('2026-09-12', '2026-09-18', 'ar-SA', arabic)).toBe('١٢–١٨ سبتمبر');
    expect(formatOfferPeriod('2026-09-12', '2026-09-18', 'de-DE', latin)).toMatch(
      /^12\.–18\. Sept?\.$/,
    );
    expect(formatOfferPeriod('2026-09-12', '2026-09-18', 'en-EG', latin)).toMatch(
      /^(Sep 12 – 18|12 – 18 Sept?|12–18 Sept?)$/,
    );
  });

  it('names both months across a month end', () => {
    expect(formatOfferPeriod('2026-09-12', '2026-10-03', 'ar-EG', arabic)).toBe(
      '١٢ سبتمبر – ٣ أكتوبر',
    );
    expect(formatOfferPeriod('2026-09-12', '2026-10-03', 'en-EG', latin)).toMatch(
      /^(Sep 12 – Oct 3|12 Sept? – 3 Oct)$/,
    );
    expect(formatOfferPeriod('2026-09-12', '2026-10-03', 'de-DE', latin)).toMatch(
      /^12\. Sept?\. – 3\. Okt\.$/,
    );
  });

  it('adds years across a year end', () => {
    expect(formatOfferPeriod('2026-12-28', '2027-01-03', 'ar-EG', arabic)).toBe(
      '٢٨ ديسمبر ٢٠٢٦ – ٣ يناير ٢٠٢٧',
    );
  });

  it('collapses a one-day offer', () => {
    expect(formatOfferPeriod('2026-09-18', '2026-09-18', 'ar-EG', arabic)).toBe('١٨ سبتمبر');
  });

  it('says from or until when one end is missing', () => {
    expect(formatOfferPeriod('2026-09-12', undefined, 'en-US', latin)).toBe('From Sep 12');
    expect(formatOfferPeriod(undefined, '2026-09-18', 'en-US', latin)).toBe('Until Sep 18');
    expect(formatOfferPeriod('2026-09-12', '', 'ar-EG', arabic)).toBe('من ١٢ سبتمبر');
    expect(formatOfferPeriod('', '2026-09-18', 'ar-SA', arabic)).toBe('حتى ١٨ سبتمبر');
    expect(formatOfferPeriod(undefined, '2026-09-18', 'de-DE', latin)).toMatch(
      /^Bis 18\. Sept?\.$/,
    );
    expect(formatOfferPeriod(undefined, '2026-09-18', 'ar-EG', latin)).toMatch(
      /^Until (Sep 18|18 Sept?)$/,
    );
  });

  it('joins free text and reversed dates as entered', () => {
    expect(formatOfferPeriod('2026-09-12', 'نهاية الأسبوع', 'ar-EG', arabic)).toBe(
      '١٢ سبتمبر – نهاية الأسبوع',
    );
    expect(formatOfferPeriod('2026-09-18', '2026-09-12', 'en-US', latin)).toBe('Sep 18 – Sep 12');
  });

  it('is empty without either date', () => {
    expect(formatOfferPeriod(undefined, undefined, 'en-EG', latin)).toBe('');
    expect(formatOfferPeriod(' ', '', 'en-EG', latin)).toBe('');
  });
});

describe('formatHijriDate', () => {
  it('prints the Umm al-Qura date in Arabic text', () => {
    expect(formatHijriDate('2026-09-18', 'ar-SA', arabic)).toBe('٧ ربيع الآخر ١٤٤٨ هـ');
    expect(formatHijriDate('2026-03-19', 'ar-EG', arabic)).toMatch(/١٤٤٧/);
  });

  it("prints the Hijri date in Latin text in the locale's language", () => {
    expect(formatHijriDate('2026-09-18', 'en-EG', latin)).toMatch(/1448 AH/);
    expect(formatHijriDate('2026-09-18', 'de-DE', latin)).toMatch(/1448/);
  });

  it('prints free text as typed and nothing without a date', () => {
    expect(formatHijriDate('آخر أيام رمضان', 'ar-SA', arabic)).toBe('آخر أيام رمضان');
    expect(formatHijriDate(undefined, 'ar-SA', arabic)).toBe('');
  });

  describe('without an Islamic calendar', () => {
    afterEach(() => {
      vi.restoreAllMocks();
    });

    it('prints nothing rather than a Gregorian date', () => {
      const resolved = Intl.DateTimeFormat.prototype.resolvedOptions;
      vi.spyOn(Intl.DateTimeFormat.prototype, 'resolvedOptions').mockImplementation(function (
        this: Intl.DateTimeFormat,
      ) {
        return { ...resolved.call(this), calendar: 'gregory' };
      });
      expect(formatHijriDate('2026-09-19', 'ar-KW', arabic)).toBe('');
    });
  });
});

describe('formatToday', () => {
  it('prints the injected day', () => {
    expect(formatToday('en-US', latin)).toBe('Sep 15, 2026');
    expect(formatToday('ar-EG', arabic)).toBe('١٥ سبتمبر ٢٠٢٦');
    expect(formatToday('de-DE', latin)).toMatch(/^15\. Sept?\. 2026$/);
  });
});

describe('offer dates', () => {
  it('formats the local calendar day', () => {
    expect(isoDay(new Date(2026, 8, 5, 23, 59))).toBe('2026-09-05');
  });

  it('only compares complete YYYY-MM-DD days', () => {
    expect(isPastIsoDay('2026-09-14', '2026-09-15')).toBe(true);
    expect(isPastIsoDay(' 2026-09-14 ', '2026-09-15')).toBe(true);
    expect(isPastIsoDay('2026-09-15', '2026-09-15')).toBe(false);
    expect(isPastIsoDay('2026-09-16', '2026-09-15')).toBe(false);
    expect(isPastIsoDay('31 Aug', '2026-09-15')).toBe(false);
    expect(isPastIsoDay('يوم الخميس', '2026-09-15')).toBe(false);
    expect(isPastIsoDay(undefined, '2026-09-15')).toBe(false);
    expect(isPastIsoDay('2026-09-14', 'today')).toBe(false);
  });
});
