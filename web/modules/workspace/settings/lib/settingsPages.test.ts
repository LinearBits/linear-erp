import { describe, expect, it } from 'vitest';
import {
  agingLabels,
  buildFinanceUpdate,
  groupPostingAccounts,
  missingPostingAccounts,
  parseAgingText,
  postingState,
  readCompanySettings,
  readFinanceForm,
  readPostingAccounts,
} from './financeSettings';
import {
  checklistProgress,
  hasTeam,
  isCompanyProfileComplete,
  resolveChecklist,
  SETUP_STEPS,
} from './gettingStarted';
import { preferencesPatch, previewFormats, readPreferences } from './preferences';
import {
  describeConfigValue,
  readFeatureSwitches,
  readRegisters,
  compareTerminalSettings,
  readTerminalConfig,
} from './posSettings';
import { dayMediumLabel } from '@erp/kit/days';
import {
  calendarDayLabel,
  initialsOf,
  readMyEmployee,
  selfServiceError,
  selfServicePatch,
} from './myProfile';

describe('finance settings', () => {
  const company = {
    currency: 'EGP',
    fiscal_year_start: 7,
    fx_rate_max_age_days: 400,
    prices_include_tax: true,
    settings: JSON.stringify({
      aging_buckets: [30, 60],
      default_bill_terms: 'net_60',
      budget_enforcement: 'block',
      document_currencies: ['usd', 'EUR'],
      receipt_footer: 'kept',
    }),
  };

  it('reads the company row, falling back to backend defaults', () => {
    expect(readFinanceForm(company)).toEqual({
      fiscalYearStart: 7,
      fxRateMaxAgeDays: 31,
      pricesIncludeTax: true,
      billTerms: 'net_60',
      agingBuckets: [30, 60],
      documentCurrencies: ['USD', 'EUR'],
      budgetEnforcement: 'block',
      subscriptionGraceDays: 7,
      subscriptionEmailInvoices: false,
    });
    expect(readFinanceForm({}).documentCurrencies).toContain('EGP');
    expect(readFinanceForm({}).billTerms).toBe('net_30');
  });

  it('parses aging columns and labels them', () => {
    expect(parseAgingText('30, 60 90')).toEqual([30, 60, 90]);
    expect(parseAgingText('60, 30')).toBeNull();
    expect(parseAgingText('')).toBeNull();
    expect(parseAgingText('1,2,3,4,5,6,7')).toBeNull();
    expect(agingLabels([30, 60])).toEqual(['Not yet due', '1–30', '31–60', 'Over 60']);
  });

  it('merges into the stored settings and drops the base from document currencies', () => {
    const form = readFinanceForm(company);
    const update = buildFinanceUpdate(
      company,
      {
        ...form,
        documentCurrencies: ['EGP', 'usd', 'JPY'],
        subscriptionEmailInvoices: true,
      },
      'egp',
    );
    expect(update['fiscal_year_start']).toBe(7);
    expect(update['prices_include_tax']).toBe(true);
    expect(update['settings']).toMatchObject({
      receipt_footer: 'kept',
      document_currencies: ['USD', 'JPY'],
      aging_buckets: [30, 60],
      default_bill_terms: 'net_60',
      subscription_email_invoices: true,
    });
    expect(readCompanySettings({ settings: 'not json' })).toEqual({});
  });

  it('groups the posting profile by account type with what is missing', () => {
    const rows = readPostingAccounts({
      items: [
        {
          symbol: 'sales_revenue',
          label: 'Sales revenue',
          account_type: 'revenue',
          account_id: 'a1',
        },
        { symbol: 'cash', label: 'Cash', account_type: 'asset', account_id: '' },
        { symbol: 'bank', label: 'Bank', account_type: 'asset', account_id: 'a2' },
        { label: 'no symbol' },
      ],
    });
    expect(rows).toHaveLength(3);
    expect(missingPostingAccounts(rows)).toBe(1);
    expect(groupPostingAccounts(rows).map((g) => [g.type, g.missing])).toEqual([
      ['asset', 1],
      ['revenue', 0],
    ]);
  });

  it('tells an empty posting profile from a complete one', () => {
    const rows = readPostingAccounts({
      items: [{ symbol: 'cash', label: 'Cash', account_type: 'asset', account_id: '' }],
    });
    expect(postingState([])).toBe('empty');
    expect(postingState(rows)).toBe('missing');
    expect(postingState(rows.map((r) => ({ ...r, accountId: 'a1' })))).toBe('complete');
  });
});

describe('getting started', () => {
  it('ticks steps from facts and leaves unknown ones unknown', () => {
    const items = resolveChecklist(
      { profile: true, product: false, sale: null },
      (s) => s.id !== 'accounts',
    );
    expect(items.map((i) => i.id)).toEqual(
      SETUP_STEPS.filter((s) => s.id !== 'accounts').map((s) => s.id),
    );
    expect(items.find((i) => i.id === 'sale')?.done).toBeNull();
    expect(checklistProgress(items)).toMatchObject({
      done: 1,
      total: 4,
      percent: 25,
      next: 'product',
    });
    expect(checklistProgress([])).toMatchObject({ percent: 0, next: null });
  });

  it('reads the profile and team facts', () => {
    expect(isCompanyProfileComplete({ address: '1 Nile St', phone: '0100' })).toBe(true);
    expect(isCompanyProfileComplete({ address: '1 Nile St', phone: ' ' })).toBe(false);
    expect(hasTeam(1, 0)).toBe(false);
    expect(hasTeam(2, null)).toBe(true);
    expect(hasTeam(null, 1)).toBe(true);
    expect(hasTeam(null, null)).toBeNull();
    expect(hasTeam(1, null)).toBeNull();
  });
});

describe('preferences', () => {
  it('reads stored preferences and rejects unknown values', () => {
    expect(
      readPreferences({
        linearbits_erp: { locale: 'ar-EG', dateStyle: 'iso', currencyDisplay: 'nope' },
      }),
    ).toEqual({
      locale: 'ar-EG',
      dateStyle: 'iso',
      currencyDisplay: 'symbol',
    });
    expect(readPreferences(null).dateStyle).toBe('medium');
    expect(preferencesPatch({ locale: '', dateStyle: 'long', currencyDisplay: 'code' })).toEqual({
      app_settings: { linearbits_erp: { locale: '', dateStyle: 'long', currencyDisplay: 'code' } },
    });
  });

  it('previews dates and amounts with the chosen formats', () => {
    const at = new Date('2026-03-05T10:00:00Z');
    const preview = previewFormats(
      { locale: 'en-US', dateStyle: 'iso', currencyDisplay: 'code' },
      at,
      1234.5,
      'EGP',
      'UTC',
    );
    expect(preview.date).toBe('2026-03-05');
    expect(preview.money).toContain('EGP');
    expect(preview.number).toBe('1,234.5');
  });
});

describe('POS settings', () => {
  it('reads feature switches and a terminal config', () => {
    expect(readFeatureSwitches({ gift_cards: true, returns: false })).toEqual({
      gift_cards: true,
      returns: false,
      discounts: false,
      customer_display: false,
      hospitality_mode: false,
      salesperson: false,
    });
    const view = readTerminalConfig({
      company_settings: {
        accepted_tenders: { cash: true, card: false },
        max_discount_pct: { cashier: 5 },
      },
      config: {
        config_name: 'Front',
        idle_timeout_minutes: 10,
        cart_settings: { a: true, b: false },
        other: 1,
      },
    });
    expect(view.tenders.find((t) => t.key === 'card')?.on).toBe(false);
    expect(view.tenders.find((t) => t.key === 'store_credit')?.on).toBe(true);
    expect(view.discountCaps).toEqual([{ tier: 'cashier', percent: 5 }]);
    expect(view.configName).toBe('Front');
    expect(view.entries.map((e) => e.key)).toEqual(['idle_timeout_minutes', 'cart_settings']);
    expect(readTerminalConfig({ config: null }).configName).toBeNull();
    expect(describeConfigValue([1, 2])).toBe('2 items');
    expect(describeConfigValue([1])).toBe('1 item');
    expect(describeConfigValue({ a: true })).toBe('1 option, 1 on');
    expect(describeConfigValue({ a: false, b: false })).toBe('2 options');
    expect(describeConfigValue({})).toBe('Defaults');
  });

  it('shows only differing register settings, including options on just one till', () => {
    const left = readTerminalConfig({ config: { config_name: 'Till', idle_timeout_minutes: 10 } });
    const right = readTerminalConfig({
      config: { config_name: 'Till', idle_timeout_minutes: 10, quick_actions: ['sale'] },
    });
    expect(compareTerminalSettings(left, right)).toEqual([
      { key: 'quick_actions', label: 'Quick actions', current: 'Default', other: '1 item' },
    ]);
    expect(compareTerminalSettings(left, left)).toEqual([]);
  });

  it('reads the registers a till config can be shown for', () => {
    expect(
      readRegisters([
        { id: 'r1', name: 'Front', code: 'F1' },
        { id: 'r2', name: '', code: 7 },
        { name: 'No id' },
      ]),
    ).toEqual([
      { id: 'r1', name: 'Front', code: 'F1' },
      { id: 'r2', name: 'Register', code: '' },
    ]);
  });
});

describe('my profile', () => {
  it('reads the employee and diffs only changed self-service fields', () => {
    expect(readMyEmployee({ employee: null })).toBeNull();
    const me = readMyEmployee({
      employee: { id: 'e1', full_name: 'Mona Adel', phone: '0100 123' },
    })!;
    expect(me.fullName).toBe('Mona Adel');
    const saved = {
      phone: me.phone,
      emergencyContactName: '',
      emergencyContactPhone: '',
      photoUrl: '',
    };
    expect(
      selfServicePatch(saved, { ...saved, phone: ' 0100 123 ', emergencyContactName: 'Ali' }),
    ).toEqual({
      emergency_contact_name: 'Ali',
    });
    expect(selfServicePatch(saved, { ...saved, phone: '' })).toEqual({ phone: '' });
  });

  it('checks fields like the server', () => {
    expect(selfServiceError('phone', '12')).toMatch(/3 digits/);
    expect(selfServiceError('phone', '+20 (100) 123-4567')).toBeNull();
    expect(selfServiceError('phone', '0100x')).toMatch(/only digits/);
    expect(selfServiceError('photoUrl', 'photo.png')).toMatch(/web address/);
    expect(selfServiceError('photoUrl', '')).toBeNull();
    expect(initialsOf('Mona Adel', '')).toBe('MA');
    expect(initialsOf('', 'sam@shop.com')).toBe('SS');
  });

  it('labels a hire date as the stored calendar day', () => {
    expect(calendarDayLabel('2024-03-15')).toBe(dayMediumLabel('2024-03-15'));
    expect(calendarDayLabel('2024-03-15T00:00:00Z')).toBe(dayMediumLabel('2024-03-15'));
    expect(calendarDayLabel('0001-01-01')).toBe('—');
    expect(calendarDayLabel(null)).toBe('—');
    expect(calendarDayLabel('soon')).toBe('—');
  });
});
