import { pickRecordLabel, type ErpRecord } from '@erp/kit/entity';
import { formatMoney } from '@erp/kit/format';

export interface PickerRowBadge {
  readonly text: string;
  readonly tone: 'owed' | 'credit' | 'price' | 'warn' | 'bad' | 'accent' | 'neutral';
}

export const PICKER_BADGE_TONE_CLS: Readonly<Record<PickerRowBadge['tone'], string>> = {
  owed: 'border-bad/30 bg-badbg/80 text-bad font-semibold',
  credit: 'border-good/30 bg-goodbg/80 text-good font-semibold',
  price: 'border-good/25 bg-goodbg/60 text-good font-semibold',
  warn: 'border-warn/30 bg-warnbg/80 text-warn font-medium',
  bad: 'border-bad/30 bg-badbg/80 text-bad font-medium',
  accent: 'border-[var(--eh-line)] bg-[var(--eh-soft)] text-[var(--eh-ink)] font-medium',
  neutral: 'border-edge bg-panel2 text-ink3 font-mono',
};

function strField(record: ErpRecord, key: string): string {
  const v = record[key];
  return typeof v === 'string' ? v.trim() : '';
}

function numField(record: ErpRecord, key: string): number {
  const v = record[key];
  if (v === null || v === undefined || v === '') return 0;
  const n = Number(v);
  return Number.isFinite(n) ? n : 0;
}

/**
 * Extracts secondary subtitle and far-right metadata badges (customer owed
 * balance, credit balance, VIP/Blocked status, product price, invoice due) for
 * a `RefPicker` dropdown row.
 */
export function pickerRowDetails(
  entity: string,
  record: ErpRecord,
  currency: string | undefined,
): { readonly subtitle: string; readonly badges: readonly PickerRowBadge[] } {
  const label = pickRecordLabel(record);
  if (entity === 'Customer') {
    const subParts = [
      strField(record, 'phone'),
      strField(record, 'email'),
      strField(record, 'customer_number'),
    ]
      .filter((s) => s && s !== label)
      .slice(0, 2);
    const badges: PickerRowBadge[] = [];
    const balance = numField(record, 'account_balance');
    const storeCredit = numField(record, 'store_credit_balance');
    const status = strField(record, 'status').toLowerCase();
    if (balance > 0.005) {
      badges.push({ text: `Owes ${formatMoney(balance, currency)}`, tone: 'owed' });
    } else if (balance < -0.005) {
      badges.push({ text: `Credit ${formatMoney(Math.abs(balance), currency)}`, tone: 'credit' });
    }
    if (storeCredit > 0.005) {
      badges.push({ text: `Store ${formatMoney(storeCredit, currency)}`, tone: 'credit' });
    }
    if (status === 'blocked') badges.push({ text: 'Blocked', tone: 'bad' });
    else if (status === 'vip') badges.push({ text: 'VIP', tone: 'accent' });
    return { subtitle: subParts.join(' · '), badges };
  }
  if (entity === 'Product' || entity === 'ProductVariant') {
    const subParts = [strField(record, 'sku'), strField(record, 'barcode')]
      .filter((s) => s && s !== label)
      .slice(0, 2);
    const rawPrice = record['price'];
    const price =
      rawPrice !== null && rawPrice !== undefined && rawPrice !== '' ? Number(rawPrice) : NaN;
    const unit = strField(record, 'unit_of_measure');
    const badges: PickerRowBadge[] = Number.isFinite(price)
      ? [{ text: `${formatMoney(price, currency)}${unit ? `/${unit}` : ''}`, tone: 'price' }]
      : [];
    return { subtitle: subParts.join(' · '), badges };
  }
  if (entity === 'Invoice' || entity === 'SalesOrder') {
    const sub = strField(record, 'customer_name');
    const docCurrency = strField(record, 'currency') || currency;
    const due = numField(record, 'balance_due');
    const total = numField(record, 'total');
    const badges: PickerRowBadge[] = [];
    if (due > 0.005) {
      badges.push({ text: `Due ${formatMoney(due, docCurrency)}`, tone: 'owed' });
    } else if (total > 0) {
      badges.push({ text: formatMoney(total, docCurrency), tone: 'price' });
    }
    return { subtitle: sub && sub !== label ? sub : '', badges };
  }
  if (entity === 'Vendor' || entity === 'Employee') {
    const subParts = [
      strField(record, 'phone'),
      strField(record, 'email'),
      strField(record, 'employee_number'),
    ]
      .filter((s) => s && s !== label)
      .slice(0, 2);
    return { subtitle: subParts.join(' · '), badges: [] };
  }
  if (entity === 'Warehouse') {
    const code = strField(record, 'code');
    return {
      subtitle: '',
      badges: code && code !== label ? [{ text: code, tone: 'neutral' }] : [],
    };
  }
  return { subtitle: '', badges: [] };
}
