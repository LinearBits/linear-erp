import type { TenantIpAllowlistSettings } from '@erp-platform/api/platformApi';
import { formatMinorUnits } from '@erp/kit/format';

export interface AllowlistDraft {
  readonly cidrs: string;
  readonly web: boolean;
  readonly api: boolean;
}

export function allowlistDraft(data: TenantIpAllowlistSettings | undefined): AllowlistDraft {
  return {
    cidrs: (data?.allowed_cidrs ?? []).join('\n'),
    web: data?.enforce_on_web === true,
    api: data?.enforce_on_api === true,
  };
}

function normalizeRange(raw: string): string | null {
  const [address = '', prefix, extra] = raw.split('/');
  if (extra !== undefined || !/^[0-9a-f:.]+$/i.test(address)) return null;
  const ipv6 = address.includes(':');
  const max = ipv6 ? 128 : 32;
  if (prefix !== undefined && (!/^\d{1,3}$/.test(prefix) || Number(prefix) > max)) return null;
  try {
    const host = new URL(`https://${ipv6 ? `[${address}]` : address}/`).hostname;
    // URL parsing accepts abbreviated and octal IPv4 addresses. Keep only dotted decimal.
    if (!ipv6 && host !== address) return null;
    return `${ipv6 ? host.slice(1, -1) : host}/${prefix === undefined ? max : Number(prefix)}`;
  } catch {
    return null;
  }
}

export function parseAllowlist(input: string) {
  const valid = new Set<string>();
  const invalid: string[] = [];
  let duplicates = 0;
  for (const entry of input.split(/[\r\n,]+/)) {
    const raw = entry.trim();
    if (!raw) continue;
    const range = normalizeRange(raw);
    if (!range) invalid.push(raw);
    else if (valid.has(range)) duplicates += 1;
    else valid.add(range);
  }
  return { ranges: [...valid], invalid, duplicates };
}

export function sameAllowlist(a: AllowlistDraft, b: AllowlistDraft): boolean {
  return a.cidrs === b.cidrs && a.web === b.web && a.api === b.api;
}

export function asRecord(value: unknown): Readonly<Record<string, unknown>> | null {
  return value && typeof value === 'object' && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : null;
}

export function billingPlans(
  plans: readonly unknown[],
  selectedCycle: 'monthly' | 'yearly',
  sub: Readonly<Record<string, unknown>> | null,
) {
  return plans.map((raw, index) => {
    const plan = asRecord(raw) ?? {};
    const code = typeof plan['code'] === 'string' ? plan['code'].trim() : '';
    const id = code || String(plan['id'] ?? index);
    const monthly = Number(plan['price_monthly_cents'] ?? 0);
    const yearly = Number(plan['price_yearly_cents'] ?? 0);
    const hasMonthly = Number.isSafeInteger(monthly) && monthly > 0;
    const hasYearly = Number.isSafeInteger(yearly) && yearly > 0;
    const cycle = hasMonthly && hasYearly ? selectedCycle : hasYearly ? 'yearly' : 'monthly';
    const included = Array.isArray(plan['included_modules'])
      ? plan['included_modules'].filter(
          (item): item is string => typeof item === 'string' && item.trim() !== '',
        )
      : [];
    const currency = String(plan['currency'] ?? 'usd').toUpperCase();
    const validCurrency = /^[A-Z]{3}$/.test(currency);
    const savings = monthly * 12 - yearly;
    const cents = cycle === 'yearly' ? yearly : monthly;
    return {
      id,
      code,
      name: String(plan['name'] ?? id),
      description: String(plan['description'] ?? ''),
      cycle,
      price:
        validCurrency && (hasMonthly || hasYearly)
          ? `${formatMinorUnits(cents, currency)} / ${cycle === 'yearly' ? 'yr' : 'mo'}`
          : '',
      included,
      saving:
        hasMonthly && hasYearly && savings > 0 && validCurrency
          ? formatMinorUnits(savings, currency)
          : '',
      current: Boolean(
        code &&
        code === sub?.['plan_code'] &&
        ['active', 'trialing'].includes(String(sub?.['status'])),
      ),
      dualCycle: hasMonthly && hasYearly,
    };
  });
}
