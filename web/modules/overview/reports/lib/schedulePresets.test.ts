import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import {
  addressesIn,
  draftProblem,
  newDraft,
  periodOptions,
  type ReportChoice,
  type ReportDays,
} from './schedules';
import {
  draftFromPreset,
  presetFromDraft,
  presetsFor,
  SCHEDULE_PRESET_CATEGORIES,
  SCHEDULE_PRESETS,
} from './schedulePresets';

const DAYS: Readonly<Record<string, ReportDays>> = { Span: 'span', AsOf: 'as_of', Live: 'now' };

/** The reports the server can write, read from its own list. */
function serverReports(): readonly ReportChoice[] {
  const source = readFileSync(
    new URL('../../../../../backend/internal/platform/reportdoc/reportdoc.go', import.meta.url),
    'utf8',
  );
  const ids = new Map(
    [...source.matchAll(/^\t(\w+)\s+= "(\w+)"$/gm)].map((match) => [match[1], match[2]]),
  );
  return [...source.matchAll(/^\t(\w+):\s+\{"([^"]+)", (\w+),/gm)].map((match) => ({
    id: ids.get(match[1]) ?? '',
    title: match[2] ?? '',
    days: DAYS[match[3] ?? ''] ?? 'span',
  }));
}

const reports = serverReports();
const page = { schedules: [], reports, time_zone: 'Africa/Cairo', email_ready: true };

describe('ready schedules', () => {
  it('has unique ids and titles, each in a known category', () => {
    for (const key of ['id', 'title'] as const)
      expect(new Set(SCHEDULE_PRESETS.map((p) => p[key])).size).toBe(SCHEDULE_PRESETS.length);
    const categories: readonly string[] = SCHEDULE_PRESET_CATEGORIES.map((c) => c.id);
    for (const item of SCHEDULE_PRESETS) expect(categories).toContain(item.category);
  });

  it('has one for every report the server can send', () => {
    expect(reports).toHaveLength(11);
    expect(new Set(SCHEDULE_PRESETS.map((p) => p.payload.report))).toEqual(
      new Set(reports.map((r) => r.id)),
    );
    expect(presetsFor(SCHEDULE_PRESETS, [])).toEqual([]);
  });

  it.each(SCHEDULE_PRESETS.map((item) => [item.id, item] as const))(
    '%s makes a schedule that lacks only its addresses',
    (_, { payload }) => {
      const blank = newDraft('s1', payload.report, page);
      const draft = draftFromPreset(payload, blank, reports);
      const options = periodOptions(reports.find((r) => r.id === payload.report)?.days);
      if (options.length > 0) expect(options.map((o) => o.value)).toContain(payload.period);
      expect(draft).toMatchObject({ ...payload, id: 's1', timeZone: 'Africa/Cairo', active: true });
      expect(payload.time).toMatch(/^([01]\d|2[0-3]):[0-5]\d$/);
      expect(addressesIn(draft.recipients)).toEqual([]);
      expect(draftProblem(draft)?.field).toBe('recipients');
      expect(draftProblem({ ...draft, recipients: 'owner@example.com' })).toBeNull();
      expect(
        JSON.stringify(presetFromDraft({ ...draft, recipients: 'a@example.com' })),
      ).not.toMatch(/@/);
    },
  );

  it('falls back to the day before when a report cannot cover the kept days', () => {
    const [first] = SCHEDULE_PRESETS;
    if (!first) throw new Error('no presets');
    const payload = { ...first.payload, report: 'ar_aging', period: 'last_7_days' };
    expect(draftFromPreset(payload, newDraft('s1', null, page), reports).period).toBe('yesterday');
  });
});
