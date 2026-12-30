import { sectionIdFrom } from '@erp/components/PageKit';
import type { SettingsEntry } from './settingsIndex';

/** Lowercase, accents off, punctuation as spaces. */
export function normalizeText(value: string): string {
  return value
    .normalize('NFKD')
    .replace(/[̀-ͯ]/g, '')
    .toLowerCase()
    .replace(/[^a-z0-9%]+/g, ' ')
    .trim();
}

function wordPrefix(text: string, term: string): boolean {
  return text.startsWith(term) || text.includes(` ${term}`);
}

/** How well an entry answers `query`; 0 when a term is found nowhere. */
export function scoreSetting(entry: SettingsEntry, query: string): number {
  const q = normalizeText(query);
  if (!q) return 0;
  const label = normalizeText(entry.label);
  const section = normalizeText(entry.section);
  const page = normalizeText(entry.page);
  const rest = normalizeText(`${entry.hint ?? ''} ${entry.keywords ?? ''}`);
  let score = label === q ? 100 : label.startsWith(q) ? 70 : label.includes(q) ? 40 : 0;
  for (const term of q.split(' ')) {
    if (wordPrefix(label, term)) score += 12;
    else if (label.includes(term)) score += 6;
    else if (wordPrefix(section, term)) score += 5;
    else if (wordPrefix(page, term)) score += 4;
    else if (rest.includes(term)) score += 2;
    else return 0;
  }
  return score;
}

/** Entries that match every word of `query`, best first. */
export function searchSettings(entries: readonly SettingsEntry[], query: string): SettingsEntry[] {
  return entries
    .map((entry, index) => ({ entry, index, score: scoreSetting(entry, query) }))
    .filter((r) => r.score > 0)
    .sort((a, b) => b.score - a.score || a.index - b.index)
    .map((r) => r.entry);
}

/** Where a result goes: the page, told which setting to focus when it can. */
export function settingHref(entry: SettingsEntry): string {
  if (!entry.focusable) return entry.to;
  const [path, hash] = entry.to.split('#', 2);
  const separator = path?.includes('?') ? '&' : '?';
  return `${path}${separator}find=${encodeURIComponent(entry.label)}${hash ? `#${hash}` : ''}`;
}

/**
 * The fold keys of the sections on the page at `path` that hold the setting
 * labelled `label` (a `?find=` jump), so the page can open them first.
 */
export function sectionsHolding(
  entries: readonly SettingsEntry[],
  label: string,
  path: string,
): string[] {
  const want = normalizeText(label);
  const page = path.replace(/\/+$/, '');
  const keys = entries
    .filter(
      (entry) =>
        (entry.to === page || entry.alternateTo === page) && normalizeText(entry.label) === want,
    )
    .map((e) => sectionIdFrom(e.section));
  return [...new Set(keys)];
}

export interface SettingsPageGroup {
  readonly page: string;
  readonly to: string;
  readonly sections: readonly {
    readonly title: string;
    readonly entries: readonly SettingsEntry[];
  }[];
}

/** Entries by page, then section, in index order. */
export function groupSettings(entries: readonly SettingsEntry[]): SettingsPageGroup[] {
  const pages = new Map<string, { to: string; sections: Map<string, SettingsEntry[]> }>();
  for (const entry of entries) {
    let page = pages.get(entry.page);
    if (!page) pages.set(entry.page, (page = { to: entry.to, sections: new Map() }));
    const list = page.sections.get(entry.section);
    if (list) list.push(entry);
    else page.sections.set(entry.section, [entry]);
  }
  return [...pages.entries()].map(([title, p]) => ({
    page: title,
    to: p.to,
    sections: [...p.sections.entries()].map(([section, list]) => ({
      title: section,
      entries: list,
    })),
  }));
}

/** `[start, end)` spans of `text` that match a word of `query`, for highlighting. */
export function matchRanges(text: string, query: string): [number, number][] {
  const terms = normalizeText(query).split(' ').filter(Boolean);
  if (terms.length === 0) return [];
  // Keep the original string offsets while matching accents and expanded ligatures.
  const offsets: [number, number][] = [];
  let lower = '';
  let position = 0;
  for (const char of text) {
    const folded = char.normalize('NFKD').replace(/[̀-ͯ]/g, '').toLowerCase();
    lower += folded;
    for (let i = 0; i < folded.length; i++) offsets.push([position, position + char.length]);
    position += char.length;
  }
  const ranges: [number, number][] = [];
  for (const term of terms) {
    let from = 0;
    for (;;) {
      const at = lower.indexOf(term, from);
      if (at === -1) break;
      ranges.push([offsets[at]![0], offsets[at + term.length - 1]![1]]);
      from = at + term.length;
    }
  }
  ranges.sort((a, b) => a[0] - b[0]);
  const merged: [number, number][] = [];
  for (const r of ranges) {
    const last = merged.at(-1);
    if (last && r[0] <= last[1]) last[1] = Math.max(last[1], r[1]);
    else merged.push([r[0], r[1]]);
  }
  return merged;
}
