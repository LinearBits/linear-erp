import { CODE_LANGUAGES, type CodeLanguage } from '../shared/code-languages';
import { epochKey, isDateMs } from './sidebar-tools';
import { isValidZone } from './time-extras';
import {
  formatClock,
  formatLongDate,
  formatZoneName,
  parseEpoch,
  type EpochUnit,
} from './time-format';

interface StoredEpoch {
  unit?: EpochUnit;
  zone?: string;
  language?: CodeLanguage;
  customZones?: string[];
  recents?: number[];
}

/**
 * The board's saved preferences, custom cities and recent moments. Reading
 * stops at the first unreadable entry; whatever was read before it stands.
 */
export function readStoredEpoch(read: (key: string) => string | null): StoredEpoch {
  const stored: StoredEpoch = {};
  try {
    const raw = read(epochKey('epoc-prefs'));
    const prefs = raw
      ? (JSON.parse(raw) as { unit?: EpochUnit; zone?: string; language?: CodeLanguage })
      : null;
    if (prefs?.unit === 'seconds' || prefs?.unit === 'milliseconds') stored.unit = prefs.unit;
    if (prefs?.zone && isValidZone(prefs.zone)) stored.zone = prefs.zone;
    if (prefs?.language && CODE_LANGUAGES.includes(prefs.language))
      stored.language = prefs.language;
    const zonesRaw = read(epochKey('epoc-zones'));
    if (zonesRaw) {
      const parsed: unknown = JSON.parse(zonesRaw);
      if (Array.isArray(parsed)) {
        stored.customZones = parsed
          .filter((z): z is string => typeof z === 'string' && isValidZone(z))
          .slice(0, 12);
      }
    }
    const recentsRaw = read(epochKey('epoc-recents'));
    if (recentsRaw) {
      const parsed: unknown = JSON.parse(recentsRaw);
      if (Array.isArray(parsed)) {
        stored.recents = parsed.filter(isDateMs).slice(0, 6);
      }
    }
  } catch {
    // Malformed storage: what was read so far stands, defaults cover the rest.
  }
  return stored;
}

/**
 * A shared link's zone (`z`) and moment (`t`). Earlier links infer the unit from length.
 */
export function sharedEpochLink(search: string): {
  zone: string | null;
  moment: { ms: number; unit: EpochUnit } | null;
} {
  const params = new URLSearchParams(search);
  const sharedZone = params.get('z');
  const sharedMoment = params.get('t');
  let moment: { ms: number; unit: EpochUnit } | null = null;
  if (sharedMoment && /^-?\d{1,16}$/.test(sharedMoment)) {
    const unit: EpochUnit =
      params.get('unit') === 'ms' || sharedMoment.replace('-', '').length > 11
        ? 'milliseconds'
        : 'seconds';
    const ms = parseEpoch(sharedMoment, unit);
    if (ms !== null) moment = { ms, unit };
  }
  return { zone: sharedZone && isValidZone(sharedZone) ? sharedZone : null, moment };
}

export function momentSearch(moment: number, zone: string): string {
  const params = new URLSearchParams({ t: String(moment), z: zone, unit: 'ms' });
  return params.toString();
}

/** The moment as plain text: its date and zone, Unix and ISO values, and the world clock. */
export function epochSummary(
  moment: number,
  zone: string,
  zones: readonly { readonly id: string; readonly city: string }[],
): string {
  return [
    `epocTime — ${formatLongDate(moment, zone)}, ${formatClock(moment, zone)} (${formatZoneName(moment, zone)})`,
    `Unix: ${Math.floor(moment / 1000)} (ms: ${moment})`,
    `ISO: ${new Date(moment).toISOString()}`,
    '',
    'World clock:',
    ...zones.map(
      (entry) =>
        `- ${entry.city}: ${formatClock(moment, entry.id, false)} (${formatZoneName(moment, entry.id)})`,
    ),
  ].join('\n');
}
