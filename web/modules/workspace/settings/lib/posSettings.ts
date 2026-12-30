import { countOf, formatCount } from '@erp/kit/format';

/**
 * Settings → POS beyond the till rules: the till features (company feature
 * flags behind `getPosFeatureSwitches` / `setPosFeatureSwitches`) and what a
 * register's till loads (`getPosTerminalConfig`).
 */

export type PosFeature =
  | 'gift_cards'
  | 'returns'
  | 'discounts'
  | 'customer_display'
  | 'hospitality_mode'
  | 'salesperson';

export const POS_FEATURES: readonly {
  readonly key: PosFeature;
  readonly label: string;
  readonly hint: string;
}[] = [
  { key: 'gift_cards', label: 'Gift cards', hint: 'Sell gift cards and take them as payment.' },
  { key: 'returns', label: 'Returns at the till', hint: 'Cashiers take returns and exchanges.' },
  {
    key: 'discounts',
    label: 'Discounts and offers',
    hint: 'Manual discounts, coupons and promotions.',
  },
  { key: 'customer_display', label: 'Customer display', hint: 'A second screen shows the cart.' },
  {
    key: 'hospitality_mode',
    label: 'Hospitality & KDS mode',
    hint: 'Enable table floor plan, modifiers, coursing, split checks, and the Kitchen Display.',
  },
  {
    key: 'salesperson',
    label: 'Ask who sold it',
    hint: 'The till asks who sold each order. They earn its commission instead of the cashier.',
  },
];

export type PosFeatureSwitches = Readonly<Record<PosFeature, boolean>>;

function record(value: unknown): Record<string, unknown> {
  return value && typeof value === 'object' && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : {};
}

export function readFeatureSwitches(payload: unknown): PosFeatureSwitches {
  const row = record(payload);
  return {
    gift_cards: row['gift_cards'] === true,
    returns: row['returns'] === true,
    discounts: row['discounts'] === true,
    customer_display: row['customer_display'] === true,
    hospitality_mode: row['hospitality_mode'] === true,
    salesperson: row['salesperson'] === true,
  };
}

/** The ways to pay at the till, the rule that switches each, and whether it is on before anyone sets it. */
export const TENDERS = [
  { key: 'cash', label: 'Cash', rule: 'accept_cash', on: true },
  { key: 'card', label: 'Card', rule: 'accept_card', on: true },
  { key: 'store_credit', label: 'Store credit', rule: 'accept_store_credit', on: true },
  { key: 'account_credit', label: 'On account', rule: 'accept_account_credit', on: true },
  { key: 'mobile_payment', label: 'Mobile wallet', rule: 'offer_mobile_payment', on: false },
  { key: 'bank_transfer', label: 'Bank transfer', rule: 'offer_bank_transfer', on: false },
  { key: 'check', label: 'Check', rule: 'offer_check', on: false },
] as const;

const TILL_TIERS = ['cashier', 'supervisor', 'manager'] as const;

interface TerminalConfigEntry {
  readonly key: string;
  readonly label: string;
  readonly value: string;
}

export interface TerminalConfigView {
  readonly tenders: readonly {
    readonly key: string;
    readonly label: string;
    readonly on: boolean;
  }[];
  /** The caps the company set; a tier missing keeps the role's built-in cap. */
  readonly discountCaps: readonly { readonly tier: string; readonly percent: number }[];
  /** The register's own terminal configuration, or null when it has none. */
  readonly configName: string | null;
  readonly entries: readonly TerminalConfigEntry[];
}

const CONFIG_LABELS: Readonly<Record<string, string>> = {
  idle_timeout_minutes: 'Locks after idle (minutes)',
  display_settings: 'Display',
  cart_settings: 'Cart',
  payment_settings: 'Payment',
  barcode_settings: 'Scanner',
  notification_settings: 'Notifications',
  security_settings: 'Security',
  customer_account_settings: 'Customer accounts',
  keyboard_shortcuts: 'Keyboard shortcuts',
  quick_actions: 'Quick actions',
  favorite_products: 'Favorite products',
  favorite_categories: 'Favorite categories',
};

/** A config value in a few words: counts for lists and objects, the text otherwise. */
export function describeConfigValue(value: unknown): string {
  if (value === null || value === undefined || value === '') return 'Not set';
  if (typeof value === 'boolean') return value ? 'On' : 'Off';
  if (typeof value === 'number' || typeof value === 'string') return String(value);
  if (Array.isArray(value)) return value.length === 0 ? 'None' : countOf(value.length, 'item');
  const keys = Object.keys(value as object);
  if (keys.length === 0) return 'Defaults';
  const on = keys.filter((k) => (value as Record<string, unknown>)[k] === true);
  return on.length > 0
    ? `${countOf(keys.length, 'option')}, ${formatCount(on.length)} on`
    : countOf(keys.length, 'option');
}

export interface RegisterOption {
  readonly id: string;
  readonly name: string;
  readonly code: string;
}

export function compareTerminalSettings(current: TerminalConfigView, other: TerminalConfigView) {
  const entries = new Map(
    [...current.entries, ...other.entries].map((entry) => [entry.key, entry.label]),
  );
  const values = (config: TerminalConfigView) =>
    new Map(config.entries.map((entry) => [entry.key, entry.value]));
  const left = values(current);
  const right = values(other);
  return [
    {
      key: 'config',
      label: 'Configuration',
      current: current.configName ?? 'Defaults',
      other: other.configName ?? 'Defaults',
    },
    ...Array.from(entries, ([key, label]) => ({
      key,
      label,
      current: left.get(key) ?? 'Default',
      other: right.get(key) ?? 'Default',
    })),
  ].filter((entry) => entry.current !== entry.other);
}

/** The registers a till's settings can be looked up for, from a `Register` list page. */
export function readRegisters(
  items: readonly Readonly<Record<string, unknown>>[],
): RegisterOption[] {
  return items
    .map((r) => ({
      id: typeof r['id'] === 'string' ? r['id'] : '',
      name: typeof r['name'] === 'string' && r['name'] ? r['name'] : 'Register',
      code: typeof r['code'] === 'string' ? r['code'] : '',
    }))
    .filter((r) => r.id);
}

export function readTerminalConfig(payload: unknown): TerminalConfigView {
  const body = record(payload);
  const company = record(body['company_settings']);
  const tenders = record(company['accepted_tenders']);
  const caps = record(company['max_discount_pct']);
  const config =
    body['config'] && typeof body['config'] === 'object' ? record(body['config']) : null;
  const entries: TerminalConfigEntry[] = config
    ? Object.keys(CONFIG_LABELS)
        .filter((key) => key in config)
        .map((key) => ({
          key,
          label: CONFIG_LABELS[key]!,
          value: describeConfigValue(config[key]),
        }))
    : [];
  return {
    tenders: TENDERS.map((t) => ({
      key: t.key,
      label: t.label,
      on: (tenders[t.key] ?? t.on) !== false,
    })),
    discountCaps: TILL_TIERS.filter((tier) => typeof caps[tier] === 'number').map((tier) => ({
      tier,
      percent: caps[tier] as number,
    })),
    configName: config
      ? typeof config['config_name'] === 'string' && config['config_name'].trim()
        ? config['config_name'].trim()
        : 'Unnamed configuration'
      : null,
    entries,
  };
}
