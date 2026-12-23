import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import { formatOfferDate } from '../../lib/dates';
import {
  convertedOfferDate,
  OfferDateField,
  offerDateMode,
  offerDatePreview,
} from './OfferDateField';

describe('offerDateMode', () => {
  it('shows a date picker for ISO days and empty values', () => {
    expect(offerDateMode('2026-09-18', false, false)).toBe('date');
    expect(offerDateMode(undefined, false, false)).toBe('date');
    expect(offerDateMode('', false, true)).toBe('date');
  });

  it('keeps free text in a text box until the user converts it', () => {
    expect(offerDateMode('نهاية الأسبوع', false, false)).toBe('text');
    expect(offerDateMode('31 Aug', true, false)).toBe('text');
    expect(offerDateMode('31 Aug', false, true)).toBe('converting');
    expect(offerDateMode('2026-02-30', false, false)).toBe('text');
  });

  it('lets the user type text over a date', () => {
    expect(offerDateMode('2026-09-18', true, false)).toBe('text');
    expect(offerDateMode(undefined, true, false)).toBe('text');
  });
});

describe('convertedOfferDate', () => {
  it('converts typed dates straight to ISO days', () => {
    expect(convertedOfferDate('18/09/2026')).toBe('2026-09-18');
    expect(convertedOfferDate('١٨.٠٩.٢٠٢٦')).toBe('2026-09-18');
  });

  it("reads ambiguous dates in the project locale's order", () => {
    expect(convertedOfferDate('09/10/2026', 'en-US')).toBe('2026-09-10');
    expect(convertedOfferDate('09/10/2026', 'en-EG')).toBe('2026-10-09');
  });

  it('asks for a pick when the text is not a date or already ISO', () => {
    expect(convertedOfferDate('نهاية الأسبوع')).toBeNull();
    expect(convertedOfferDate('2026-09-18')).toBeNull();
    expect(convertedOfferDate(undefined)).toBeNull();
  });
});

describe('offerDatePreview', () => {
  const today = new Date(2026, 8, 16);

  it('prints a picked day the way the date tokens do', () => {
    expect(offerDatePreview('2026-09-18', 'en-EG', today)).toEqual({
      latin: formatOfferDate('2026-09-18', 'en-EG', { today }),
      arabic: null,
    });
    expect(offerDatePreview('2027-01-02', 'en-EG', today)?.latin).toContain('2027');
  });

  it('adds the Arabic form in an Arabic project', () => {
    const preview = offerDatePreview('2026-09-18', 'ar-SA', today);
    expect(preview?.arabic).toBe(formatOfferDate('2026-09-18', 'ar-SA', { arabic: true, today }));
    expect(preview?.arabic).toMatch(/١٨/);
    expect(preview?.latin).toMatch(/18/);
  });

  it('has nothing to show for free text or an empty field', () => {
    expect(offerDatePreview('End of the week', 'en-EG', today)).toBeNull();
    expect(offerDatePreview(undefined, 'en-EG', today)).toBeNull();
  });
});

describe('OfferDateField', () => {
  const render = (value: string | undefined, locale = 'en-EG') =>
    renderToStaticMarkup(
      createElement(OfferDateField, {
        label: 'Valid until',
        value,
        locale,
        describedBy: 'issue',
        onChange: () => undefined,
      }),
    );

  it('shows an ISO day in a date input with how it prints', () => {
    const html = render('2026-09-18');
    expect(html).toMatch(/<input[^>]*type="date"[^>]*value="2026-09-18"/);
    expect(html).toMatch(
      /aria-label="Type valid until as text"(?: tabindex="0")? data-tip="Type text instead"/,
    );
    expect(html).not.toContain('title=');
    expect(html).toMatch(/aria-describedby="issue [^"]+"/);
    expect(html).toContain(`>Prints as ${formatOfferDate('2026-09-18', 'en-EG')}</small>`);
  });

  it('previews the Arabic form in an Arabic project', () => {
    expect(render('2026-09-18', 'ar-EG')).toContain(
      `<bdi lang="ar" dir="rtl">${formatOfferDate('2026-09-18', 'ar-EG', { arabic: true })}</bdi>`,
    );
  });

  it('never blanks legacy free text', () => {
    const html = render('نهاية الأسبوع');
    expect(html).toMatch(/<input[^>]*type="text"[^>]*value="نهاية الأسبوع"/);
    expect(html).not.toContain('type="date"');
    expect(html).toMatch(
      /aria-label="Pick valid until from a calendar"(?: tabindex="0")? data-tip="Use a date"/,
    );
    expect(html).toContain('Prints as typed');
    expect(html).toMatch(/aria-describedby="issue [^"]+"/);
  });

  it('renders an empty date input without a value', () => {
    const html = render(undefined);
    expect(html).toMatch(/<input[^>]*type="date"[^>]*value=""/);
    expect(html).not.toContain('offer-date__hint');
    expect(html).toContain('aria-describedby="issue"');
  });
});
