import {
  CalendarCheckIcon,
  CalendarClockIcon,
  CalendarX2Icon,
  ClockIcon,
  UserXIcon,
  type LucideIcon,
} from 'lucide-react';
import { formatCount, formatPercent } from '@erp/kit/format';
import { KpiStripSkeleton } from '@erp/components/CommerceBlocks';
import { KpiRow } from '@erp/components/HubParts';
import { StatTile, type TileTone } from '@erp/components/charts/StatParts';
import type { BookingStats, CalendarView } from '../lib/calendar';

interface Tile {
  readonly label: string;
  readonly value: string;
  readonly hint: string;
  readonly icon: LucideIcon;
  readonly tone?: TileTone;
}

function totalLabel(view: CalendarView, isToday: boolean): string {
  if (view === 'week') return 'Appointments this week';
  return isToday ? 'Appointments today' : 'Appointments this day';
}

function statTiles(stats: BookingStats, view: CalendarView, isToday: boolean): readonly Tile[] {
  return [
    {
      label: totalLabel(view, isToday),
      value: formatCount(stats.total),
      hint: `${formatCount(stats.confirmed)} confirmed`,
      icon: CalendarCheckIcon,
    },
    {
      label: 'To confirm',
      value: formatCount(stats.unconfirmed),
      hint: 'Draft or scheduled',
      icon: CalendarClockIcon,
      ...(stats.unconfirmed > 0 ? { tone: 'warn' as const } : {}),
    },
    {
      label: 'Still to come',
      value: formatCount(stats.upcoming),
      hint: 'Open and not started',
      icon: ClockIcon,
    },
    {
      label: 'No-shows',
      value: formatCount(stats.noShow),
      hint:
        stats.noShowRate === null
          ? 'None due yet'
          : `${formatPercent(stats.noShowRate * 100, 0)} of visits due`,
      icon: UserXIcon,
      ...(stats.noShow > 0 ? { tone: 'bad' as const } : {}),
    },
    {
      label: 'Cancelled',
      value: formatCount(stats.cancelled),
      hint: `${formatCount(stats.completed)} completed`,
      icon: CalendarX2Icon,
    },
  ];
}

/** The calendar's headline figures for the day or week shown. */
export function BookingFigures({
  stats,
  view,
  isToday,
  loading,
  busy,
}: {
  readonly stats: BookingStats;
  readonly view: CalendarView;
  /** The day shown is today (day view). */
  readonly isToday: boolean;
  /** The first read is on its way. */
  readonly loading: boolean;
  /** The figures are being read again. */
  readonly busy: boolean;
}) {
  const tiles = statTiles(stats, view, isToday);
  if (loading) return <KpiStripSkeleton count={tiles.length} />;
  return (
    <KpiRow label="Booking figures" busy={busy}>
      {tiles.map((t) => (
        <StatTile
          key={t.label}
          label={t.label}
          value={t.value}
          hint={t.hint}
          icon={t.icon}
          tone={t.tone}
        />
      ))}
    </KpiRow>
  );
}
