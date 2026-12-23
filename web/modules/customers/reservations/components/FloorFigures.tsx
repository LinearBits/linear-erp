import {
  ArmchairIcon,
  CalendarClockIcon,
  ClockIcon,
  UserXIcon,
  UsersIcon,
  type LucideIcon,
} from 'lucide-react';
import { countOf, formatCount, formatTime } from '@erp/kit/format';
import { KpiStripSkeleton } from '@erp/components/CommerceBlocks';
import { KpiRow } from '@erp/components/HubParts';
import { StatTile, type TileTone } from '@erp/components/charts/StatParts';
import type { DaySummary, FloorSummary } from '../lib/floor';

interface LiveFigures {
  readonly late: number;
  readonly waiting: number;
}

interface Tile {
  readonly label: string;
  readonly value: string;
  readonly hint: string;
  readonly icon: LucideIcon;
  readonly tone?: TileTone;
}

function statTiles({
  summary,
  floor,
  at,
  live,
}: {
  readonly summary: DaySummary;
  readonly floor: FloorSummary;
  readonly at: Date;
  /** On the live floor: parties running late and waiting for a table. */
  readonly live: LiveFigures | null;
}): readonly Tile[] {
  return [
    {
      label: 'Bookings',
      value: formatCount(summary.bookings),
      hint: `${formatCount(summary.confirmed)} confirmed · ${formatCount(summary.seated)} seated`,
      icon: CalendarClockIcon,
    },
    {
      label: 'Guests expected',
      value: formatCount(summary.covers),
      hint: 'Open and seated parties',
      icon: UsersIcon,
    },
    {
      label: 'To confirm',
      value: formatCount(summary.waiting),
      hint: 'Pending, draft or booked',
      icon: CalendarClockIcon,
      ...(summary.waiting > 0 ? { tone: 'warn' as const } : {}),
    },
    {
      label: `Free at ${formatTime(at)}`,
      value: `${formatCount(floor.freeTables)} / ${formatCount(floor.tables)}`,
      hint: floor.seats ? `${countOf(floor.seats, 'seat')} on the floor` : 'Tables on the floor',
      icon: ArmchairIcon,
      ...(floor.tables > 0 && floor.freeTables === 0 ? { tone: 'bad' as const } : {}),
    },
    ...(live
      ? [
          {
            label: 'Running late',
            value: formatCount(live.late),
            hint: `${formatCount(live.waiting)} waiting for a table`,
            icon: ClockIcon,
            ...(live.late > 0 ? { tone: 'warn' as const } : {}),
          },
        ]
      : []),
    {
      label: 'No-shows',
      value: formatCount(summary.noShow),
      hint: `${formatCount(summary.cancelled)} cancelled`,
      icon: UserXIcon,
      ...(summary.noShow > 0 ? { tone: 'bad' as const } : {}),
    },
  ];
}

/** The floor's headline figures for the day and the time shown. */
export function FloorFigures({
  loading,
  busy,
  ...figures
}: {
  readonly summary: DaySummary;
  readonly floor: FloorSummary;
  readonly at: Date;
  /** On the live floor: parties running late and waiting for a table. */
  readonly live: LiveFigures | null;
  /** The first read is on its way. */
  readonly loading: boolean;
  /** The figures are being read again. */
  readonly busy: boolean;
}) {
  const tiles = statTiles(figures);
  if (loading) return <KpiStripSkeleton count={tiles.length} />;
  return (
    <KpiRow label="Floor figures" busy={busy}>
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
