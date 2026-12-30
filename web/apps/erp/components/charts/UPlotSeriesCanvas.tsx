import { useEffect, useRef, useState } from 'react';
import type uPlot from 'uplot';
import { canUseCanvas2d, resolveCssColor } from './canvasSupport';

export interface UPlotSeriesDef {
  readonly label: string;
  readonly stroke: string;
  readonly fill?: string | undefined;
  readonly values: readonly number[];
}

function attachUPlot(
  host: HTMLDivElement | null,
  labels: readonly string[],
  series: readonly UPlotSeriesDef[],
  height: number,
  formatAxis: (value: number) => string,
  onReady: (ready: boolean) => void,
): (() => void) | undefined {
  if (!host || !canUseCanvas2d() || labels.length === 0 || series.length === 0) {
    return undefined;
  }
  let tornDown = false;
  let chart: uPlot | null = null;
  let ro: ResizeObserver | null = null;

  void Promise.all([import('uplot'), import('uplot/dist/uPlot.min.css')])
    .then(([{ default: UPlot }]) => {
      if (tornDown) return;
      const xs = labels.map((_, i) => i);
      const data: uPlot.AlignedData = [xs, ...series.map((s) => s.values.map((v) => v ?? 0))];
      const width = Math.max(240, host.clientWidth || 480);
      const opts: uPlot.Options = {
        width,
        height,
        cursor: { drag: { x: true, y: false } },
        scales: { x: { time: false } },
        axes: [
          {
            stroke: resolveCssColor('var(--ink3, #6b7280)', host),
            values: (_u, splits) => splits.map((s) => labels[Math.round(s)] ?? ''),
          },
          {
            stroke: resolveCssColor('var(--ink3, #6b7280)', host),
            values: (_u, splits) => splits.map((v) => formatAxis(v)),
          },
        ],
        series: [
          { label: 'Index' },
          ...series.map((s) => ({
            label: s.label,
            stroke: resolveCssColor(s.stroke, host),
            ...(s.fill ? { fill: resolveCssColor(s.fill, host) } : {}),
            width: 2,
          })),
        ],
      };
      chart = new UPlot(opts, data, host);
      if (typeof ResizeObserver === 'function') {
        ro = new ResizeObserver((entries) => {
          const nextW = entries[0]?.contentRect.width;
          if (chart && nextW && nextW > 0) chart.setSize({ width: Math.floor(nextW), height });
        });
        ro.observe(host);
      }
      onReady(true);
    })
    .catch(() => {
      // Leave fallback DOM/SVG active cleanly.
    });

  return () => {
    tornDown = true;
    ro?.disconnect();
    chart?.destroy();
    chart = null;
    onReady(false);
  };
}

/**
 * Lazy uPlot time-series canvas with wheel/drag zoom support and automatic CSS
 * custom-property resolution. Returns `null` when Canvas 2D is unavailable so
 * SVG/DOM fallbacks and unit tests render cleanly.
 */
export function UPlotSeriesCanvas({
  labels,
  series,
  height = 180,
  ariaLabel,
  formatAxis = (v) => String(v),
}: {
  readonly labels: readonly string[];
  readonly series: readonly UPlotSeriesDef[];
  readonly height?: number | undefined;
  readonly ariaLabel?: string | undefined;
  readonly formatAxis?: ((value: number) => string) | undefined;
}) {
  const hostRef = useRef<HTMLDivElement>(null);
  const [ready, setReady] = useState(false);

  useEffect(
    () => attachUPlot(hostRef.current, labels, series, height, formatAxis, setReady),
    [formatAxis, height, labels, series],
  );

  if (!canUseCanvas2d()) return null;

  return (
    <div
      ref={hostRef}
      aria-label={ariaLabel}
      data-uplot-ready={ready ? 'true' : 'false'}
      className="w-full overflow-hidden"
    />
  );
}
