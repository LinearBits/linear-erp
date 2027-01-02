import { callErpFunction } from '@erp-platform/api/client';

export interface PosTerminalConfigData {
  readonly id?: string | undefined;
  readonly registerId?: string | undefined;
  readonly favoriteProducts: readonly string[];
  readonly favoriteCategories: readonly string[];
  readonly displaySettings: Readonly<Record<string, unknown>>;
  readonly cartSettings: Readonly<Record<string, unknown>>;
  readonly paymentSettings: Readonly<Record<string, unknown>>;
  readonly keyboardShortcuts: Readonly<Record<string, unknown>>;
}

function asMap(value: unknown): Record<string, unknown> | null {
  return value && typeof value === 'object' ? (value as Record<string, unknown>) : null;
}

function parseTerminalConfig(raw: unknown): PosTerminalConfigData | null {
  const cfg = asMap(raw);
  if (!cfg) return null;
  const favProducts = Array.isArray(cfg['favorite_products'])
    ? cfg['favorite_products'].filter((v): v is string => typeof v === 'string' && v.trim() !== '')
    : [];
  const favCats = Array.isArray(cfg['favorite_categories'])
    ? cfg['favorite_categories'].filter(
        (v): v is string => typeof v === 'string' && v.trim() !== '',
      )
    : [];
  return {
    id: typeof cfg['id'] === 'string' ? cfg['id'] : undefined,
    registerId: typeof cfg['register_id'] === 'string' ? cfg['register_id'] : undefined,
    favoriteProducts: favProducts,
    favoriteCategories: favCats,
    displaySettings: asMap(cfg['display_settings']) ?? {},
    cartSettings: asMap(cfg['cart_settings']) ?? {},
    paymentSettings: asMap(cfg['payment_settings']) ?? {},
    keyboardShortcuts: asMap(cfg['keyboard_shortcuts']) ?? {},
  };
}

export async function fetchPosTerminalConfig(
  registerId: string,
  signal?: AbortSignal,
): Promise<{ readonly config: PosTerminalConfigData | null }> {
  const res = await callErpFunction<Record<string, unknown> | null>(
    'getPosTerminalConfig',
    { register_id: registerId },
    signal,
  );
  return { config: parseTerminalConfig(res?.['config']) };
}

export async function savePosTerminalConfig(
  registerId: string,
  patch: {
    readonly favorite_products?: readonly string[] | undefined;
    readonly favorite_categories?: readonly string[] | undefined;
    readonly display_settings?: Readonly<Record<string, unknown>> | undefined;
    readonly cart_settings?: Readonly<Record<string, unknown>> | undefined;
    readonly payment_settings?: Readonly<Record<string, unknown>> | undefined;
    readonly keyboard_shortcuts?: Readonly<Record<string, unknown>> | undefined;
  },
): Promise<{ readonly config: PosTerminalConfigData | null }> {
  const res = await callErpFunction<Record<string, unknown> | null>('savePosTerminalConfig', {
    register_id: registerId,
    ...patch,
  });
  return { config: parseTerminalConfig(res?.['config']) };
}
