import { callErpFunction } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';

type SettingRow = Readonly<Record<string, unknown>>;

/** `getModuleSettings` as the settings screens read it; the cache entry is shared with them. */
interface BookingSettings {
  readonly rows?: readonly SettingRow[] | null;
}

/**
 * The share of a booking's price the company charges a customer who does not
 * come (`no_show_fee_percent`), 0 when it charges nothing. A stored value comes
 * back as a number or as JSON text; one the server would not use counts as 0,
 * as bookingsettings.Load reads it.
 */
export function noShowFeePercent(rows: readonly SettingRow[]): number {
  let value = rows.find((row) => row['setting_key'] === 'no_show_fee_percent')?.['setting_value'];
  for (let depth = 0; depth < 2 && typeof value === 'string' && value.trim() !== ''; depth++) {
    try {
      value = JSON.parse(value) as unknown;
    } catch {
      break;
    }
  }
  const percent =
    typeof value === 'number' ? value : typeof value === 'string' ? Number(value) : NaN;
  return Number.isFinite(percent) && percent > 0 && percent <= 100 ? percent : 0;
}

/** The company's no-show fee in percent, or null until it is known. */
export function useNoShowFeePercent(): number | null {
  const settings = useErpResource('settings:rules:bookings', (signal) =>
    callErpFunction<BookingSettings | null>('getModuleSettings', { category: 'bookings' }, signal),
  );
  return settings.data === undefined ? null : noShowFeePercent(settings.data?.rows ?? []);
}
