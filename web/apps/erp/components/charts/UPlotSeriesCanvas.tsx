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
  bare: boolean,
  yDomain: readonly [number, number] | undefined,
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
      const width = Math.max(120, host.clientWidth || 480);
      const chartHeight = bare ? Math.max(80, host.clientHeight || height) : height;
      const opts: uPlot.Options = {
        width,
        height: chartHeight,
        ...(bare
          ? {
              padding: [0, 0, 0, 0] as [number, number, number, number],
              legend: { show: false },
              cursor: { show: false, drag: { x: false, y: false } },
            }
          : {
              cursor: { drag: { x: true, y: false } },
            }),
        scales: {
          x: {
            time: false,
            ...(bare ? { min: 0, max: Math.max(1, labels.length - 1) } : {}),
          },
          ...(yDomain ? { y: { min: yDomain[0], max: yDomain[1], auto: false } } : {}),
        },
        axes: bare
          ? [{ show: false }, { show: false }]
          : [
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
          const rect = entries[0]?.contentRect;
          if (chart && rect && rect.width > 0) {
            const nextH = bare && rect.height > 0 ? Math.floor(rect.height) : chartHeight;
            chart.setSize({ width: Math.floor(rect.width), height: nextH });
          }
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
 *
 * Pass `bare` when the parent renders its own aligned HTML axes, legend, and
 * hover readout (e.g., `TrendChart`, `MultiSeriesChart`) so uPlot does not
 * paint a second overlapping set of axes or legend.
 */
export function UPlotSeriesCanvas({
  labels,
  series,
  height = 180,
  ariaLabel,
  formatAxis = (v) => String(v),
  bare = false,
  yDomain,
}: {
  readonly labels: readonly string[];
  readonly series: readonly UPlotSeriesDef[];
  readonly height?: number | undefined;
  readonly ariaLabel?: string | undefined;
  readonly formatAxis?: ((value: number) => string) | undefined;
  readonly bare?: boolean | undefined;
  readonly yDomain?: readonly [number, number] | undefined;
}) {
  const hostRef = useRef<HTMLDivElement>(null);
  const [ready, setReady] = useState(false);

  const yMin = yDomain?.[0];
  const yMax = yDomain?.[1];
  useEffect(
    () =>
      attachUPlot(
        hostRef.current,
        labels,
        series,
        height,
        formatAxis,
        bare,
        yMin !== undefined && yMax !== undefined ? [yMin, yMax] : undefined,
        setReady,
      ),
    [bare, formatAxis, height, labels, series, yMax, yMin],
  );

  if (!canUseCanvas2d()) return null;

  return (
    <div
      ref={hostRef}
      aria-label={ariaLabel}
      data-uplot-ready={ready ? 'true' : 'false'}
      className={bare ? 'absolute inset-0 size-full overflow-hidden' : 'w-full overflow-hidden'}
    />
  );
}
