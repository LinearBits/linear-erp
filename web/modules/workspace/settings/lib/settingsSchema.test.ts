import { describe, expect, it } from 'vitest';
import {
  MODULE_SETTINGS,
  changedSettingValues,
  coerceSettingValue,
  currentSettingValues,
  customizedKeys,
  decodeSettingValue,
  describeSetting,
  findModuleSettings,
  parseSettingInput,
  schemaFields,
  type SettingField,
} from './settingsSchema';

const sales = findModuleSettings('sales')!;
const workflow = findModuleSettings('workflow')!;
const field = (category: string, key: string): SettingField =>
  schemaFields(findModuleSettings(category)!).find((f) => f.key === key)!;

describe('module settings schemas', () => {
  it('covers each category saveModuleSettings accepts, with unique keys', () => {
    expect(MODULE_SETTINGS.map((s) => s.category).sort()).toEqual([
      'bookings',
      'collections',
      'hr',
      'memberships',
      'payroll',
      'reports',
      'sales',
      'tax',
      'workflow',
    ]);
    for (const schema of MODULE_SETTINGS) {
      const keys = schemaFields(schema).map((f) => f.key);
      expect(new Set(keys).size).toBe(keys.length);
    }
    expect(findModuleSettings(' Sales ')).toBe(sales);
    expect(findModuleSettings('pos')).toBeUndefined();
  });

  it('decodes stored values in every form the server returns', () => {
    expect(decodeSettingValue('"net_60"')).toBe('net_60');
    expect(decodeSettingValue('"\\"net_60\\""')).toBe('net_60');
    expect(decodeSettingValue('net_60')).toBe('net_60');
    expect(decodeSettingValue('30')).toBe(30);
    expect(decodeSettingValue('true')).toBe(true);
    expect(decodeSettingValue(45)).toBe(45);
  });

  it('reads saved rows, keeping defaults for unsaved or unusable values', () => {
    const values = currentSettingValues(sales, [
      { setting_key: 'default_payment_terms', setting_value: '"net_60"' },
      { setting_key: 'quotation_validity_days', setting_value: 400 },
      { setting_key: 'credit_check_invoices', setting_value: 'true' },
      { setting_key: 'quotation_prefix', setting_value: 123 },
    ]);
    expect(values['default_payment_terms']).toBe('net_60');
    expect(values['quotation_validity_days']).toBe(30);
    expect(values['credit_check_invoices']).toBe(true);
    expect(values['quotation_prefix']).toBe('123');
    expect(values['order_invoice_status']).toBe('sent');
    expect(customizedKeys(sales, values).sort()).toEqual(
      ['credit_check_invoices', 'default_payment_terms', 'quotation_prefix'].sort(),
    );
  });

  it('keeps numeric select options numeric', () => {
    const retention = field('workflow', 'run_history_retention_days');
    expect(coerceSettingValue(retention, '90')).toBe(90);
    expect(coerceSettingValue(retention, 45)).toBeNull();
    expect(parseSettingInput(retention, '365')).toEqual({ value: 365 });
  });

  it('validates input against the Go validators', () => {
    expect(parseSettingInput(field('sales', 'quotation_prefix'), '')).toHaveProperty('error');
    expect(parseSettingInput(field('sales', 'quotation_prefix'), 'Q-1')).toHaveProperty('error');
    expect(parseSettingInput(field('sales', 'quotation_prefix'), 'QUO')).toEqual({ value: 'QUO' });
    expect(parseSettingInput(field('hr', 'employee_number_prefix'), '')).toEqual({ value: '' });
    expect(parseSettingInput(field('hr', 'workday_start'), '9:00')).toHaveProperty('error');
    expect(parseSettingInput(field('hr', 'workday_start'), '09:00')).toEqual({ value: '09:00' });
    expect(parseSettingInput(field('payroll', 'overtime_multiplier'), '1.75')).toEqual({
      value: 1.75,
    });
    expect(parseSettingInput(field('payroll', 'pay_day'), '1.5')).toHaveProperty('error');
    expect(parseSettingInput(field('reports', 'refresh_interval_minutes'), '61')).toHaveProperty(
      'error',
    );
    expect(parseSettingInput(field('tax', 'purchase_prices_include_tax'), true)).toEqual({
      value: true,
    });
    expect(field('tax', 'tax_on_deposits')).toMatchObject({
      defaultValue: false,
      hint: expect.stringContaining('ask your accountant'),
    });
  });

  it('takes a no-show fee of 0 to 100 percent of the price, off by default', () => {
    const bookings = findModuleSettings('bookings')!;
    const fee = field('bookings', 'no_show_fee_percent');
    expect(currentSettingValues(bookings, [])['no_show_fee_percent']).toBe(0);
    expect(
      currentSettingValues(bookings, [
        { setting_key: 'no_show_fee_percent', setting_value: '12.5' },
      ])['no_show_fee_percent'],
    ).toBe(12.5);
    expect(
      currentSettingValues(bookings, [
        { setting_key: 'no_show_fee_percent', setting_value: '250' },
      ])['no_show_fee_percent'],
    ).toBe(0);
    expect(parseSettingInput(fee, '25')).toEqual({ value: 25 });
    expect(parseSettingInput(fee, '12.5')).toEqual({ value: 12.5 });
    expect(parseSettingInput(fee, '101')).toHaveProperty('error');
    expect(parseSettingInput(fee, '-1')).toHaveProperty('error');
    expect(describeSetting(fee, 0)).toBe('No fee');
    expect(describeSetting(fee, 25)).toBe('25 % of the price');
    const saved = currentSettingValues(bookings, []);
    expect(changedSettingValues(bookings, saved, { ...saved, no_show_fee_percent: 25 })).toEqual([
      { key: 'no_show_fee_percent', value: '25', data_type: 'number' },
    ]);
  });

  it('saves only changed keys as JSON text with their type', () => {
    const saved = currentSettingValues(workflow, []);
    expect(
      changedSettingValues(workflow, saved, {
        ...saved,
        approval_reminder_hours: 24,
        failed_run_notify: 'admins',
        allow_admin_self_approval: true,
      }),
    ).toEqual([
      { key: 'approval_reminder_hours', value: '24', data_type: 'number' },
      { key: 'failed_run_notify', value: '"admins"', data_type: 'string' },
    ]);
  });

  it('describes values for summaries', () => {
    expect(describeSetting(field('sales', 'default_payment_terms'), 'net_30')).toBe('Net 30');
    expect(describeSetting(field('sales', 'credit_check_invoices'), false)).toBe('Off');
    expect(describeSetting(field('sales', 'quotation_validity_days'), 14)).toBe('14 days');
    expect(describeSetting(field('sales', 'default_warehouse_id'), '')).toBe('Company default');
    expect(describeSetting(field('sales', 'layaway_keep_account_id'), '')).toBe('None');
    expect(describeSetting(field('sales', 'layaway_keep_account_id'), 'a1')).toBe(
      'A chosen account',
    );
    expect(describeSetting(field('sales', 'layaway_keep_percent'), 0)).toBe('Nothing');
    expect(describeSetting(field('sales', 'gift_card_validity_months'), 0)).toBe('Never');
    expect(describeSetting(field('sales', 'gift_card_validity_months'), 24)).toBe('24 months');
    expect(describeSetting(field('sales', 'gift_card_auto_breakage'), true)).toBe('On');
  });
});
