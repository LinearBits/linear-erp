export interface ThresholdZoneRun {
  readonly startIndex: number;
  readonly endIndex: number;
  readonly lower: number;
  readonly upper: number;
}

export interface ThresholdZoneSpec {
  readonly id: string;
  readonly label: string;
  readonly color: string;
  readonly lower: number;
  readonly upper?: number | undefined;
  readonly isAlwaysVisible?: boolean | undefined;
}

/**
 * Collapses contiguous identical `[lower, upper]` bounds into horizontal step runs.
 * Adapted from `ComposedChartThresholdZones.utils.ts` (Apache-2.0).
 */
export function getThresholdZoneRuns(
  ranges: readonly (readonly [number, number] | null)[],
): ThresholdZoneRun[] {
  const runs: ThresholdZoneRun[] = [];
  for (let i = 0; i < ranges.length; i += 1) {
    const range = ranges[i];
    if (!range) continue;
    const prev = runs[runs.length - 1];
    if (prev && prev.endIndex === i - 1 && prev.lower === range[0] && prev.upper === range[1]) {
      runs[runs.length - 1] = { ...prev, endIndex: i };
    } else {
      runs.push({ startIndex: i, endIndex: i, lower: range[0], upper: range[1] });
    }
  }
  return runs;
}

/** Returns the index of the highest non-always-visible zone crossed by `values`. */
export function getHighestCrossedThresholdZone(
  values: readonly (number | null | undefined)[],
  zones: readonly {
    readonly runs: readonly ThresholdZoneRun[];
    readonly isAlwaysVisible?: boolean | undefined;
  }[],
): number | undefined {
  for (let z = zones.length - 1; z >= 0; z -= 1) {
    const zone = zones[z]!;
    if (zone.isAlwaysVisible) continue;
    for (const run of zone.runs) {
      if (!Number.isFinite(run.lower)) continue;
      for (let i = run.startIndex; i <= run.endIndex; i += 1) {
        const val = values[i];
        if (typeof val === 'number' && Number.isFinite(val) && val >= 0 && val > run.lower) {
          return z;
        }
      }
    }
  }
  return undefined;
}

export interface ThresholdZoneLineProps {
  readonly x?: number | undefined;
  readonly y?: number | undefined;
  readonly width?: number | undefined;
  readonly height?: number | undefined;
  readonly stroke?: string | undefined;
  readonly strokeOpacity?: number | undefined;
  readonly label?: string | undefined;
  readonly isRising?: boolean | undefined;
}

/**
 * ThresholdZoneLine — dashed SVG step-threshold boundary line for SLA, budget
 * cap, credit-limit, or minimum-stock charts.
 *
 * Adapted from Supabase Studio
 * `apps/studio/components/ui/Charts/ThresholdZoneLine.tsx` (Apache-2.0).
 */
export function ThresholdZoneLine({
  x = 0,
  y = 0,
  width = 0,
  height = 0,
  stroke = 'var(--warn)',
  strokeOpacity = 0.9,
  label,
  isRising = false,
}: ThresholdZoneLineProps) {
  const startY = isRising ? y + height : y;
  const endY = isRising ? y : y + height;
  return (
    <path
      d={`M ${x} ${startY} V ${endY} H ${x + width}`}
      fill="none"
      stroke={stroke}
      strokeOpacity={strokeOpacity}
      strokeWidth={1}
      strokeDasharray="4 4"
      pointerEvents="none"
    >
      {label ? <title>{label}</title> : null}
    </path>
  );
}
