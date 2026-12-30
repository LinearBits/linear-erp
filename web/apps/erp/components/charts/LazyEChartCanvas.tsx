import { useEffect, useRef, useState } from 'react';
import { canUseCanvas2d } from './canvasSupport';

export interface LazyEChartOption {
  readonly [key: string]: unknown;
}

interface EChartHandle {
  setOption: (opt: unknown, notMerge?: boolean) => void;
  resize: () => void;
  dispose: () => void;
  on: (event: string, cb: (params: { dataIndex?: number; name?: string }) => void) => void;
}

function attachEChart(
  host: HTMLDivElement | null,
  option: LazyEChartOption,
  onSelectRef: { current: ((index: number, name: string) => void) | undefined },
  onReady: (ready: boolean) => void,
): (() => void) | undefined {
  if (!host || !canUseCanvas2d()) return undefined;
  let tornDown = false;
  let instance: EChartHandle | null = null;
  let ro: ResizeObserver | null = null;

  void Promise.all([
    import('echarts/core'),
    import('echarts/charts'),
    import('echarts/components'),
    import('echarts/renderers'),
  ])
    .then(([core, charts, comps, renderers]) => {
      if (tornDown) return;
      core.use([
        charts.BarChart,
        charts.LineChart,
        charts.HeatmapChart,
        comps.GridComponent,
        comps.TooltipComponent,
        comps.LegendComponent,
        renderers.CanvasRenderer,
      ]);
      const chart = core.init(host, undefined, { renderer: 'canvas' });
      instance = chart as unknown as EChartHandle;
      chart.setOption(option, true);
      chart.on('click', (params: { dataIndex?: number; name?: string }) => {
        if (typeof params.dataIndex === 'number' && typeof params.name === 'string') {
          onSelectRef.current?.(params.dataIndex, params.name);
        }
      });
      if (typeof ResizeObserver === 'function') {
        ro = new ResizeObserver(() => instance?.resize());
        ro.observe(host);
      }
      onReady(true);
    })
    .catch(() => {
      // Fallback SVG/DOM stays active if the lazy chunk fails to load.
    });

  return () => {
    tornDown = true;
    ro?.disconnect();
    instance?.dispose();
    instance = null;
    onReady(false);
  };
}

/**
 * Progressively enhances a data visualization with Apache ECharts (tree-shaken
 * core + Canvas renderer) when Canvas 2D is available, rendering nothing extra in
 * headless test environments while keeping the host container's SVG/sr-only
 * fallback untouched.
 */
export function LazyEChartCanvas({
  option,
  heightClass = 'h-48',
  onSelectIndex,
  ariaLabel,
  className,
}: {
  readonly option: LazyEChartOption;
  readonly heightClass?: string | undefined;
  readonly ariaLabel?: string | undefined;
  readonly className?: string | undefined;
  readonly onSelectIndex?: ((index: number, name: string) => void) | undefined;
}) {
  const hostRef = useRef<HTMLDivElement>(null);
  const onSelectRef = useRef(onSelectIndex);
  onSelectRef.current = onSelectIndex;
  const [ready, setReady] = useState(false);

  useEffect(() => attachEChart(hostRef.current, option, onSelectRef, setReady), [option]);

  if (!canUseCanvas2d()) return null;

  return (
    <div
      ref={hostRef}
      aria-label={ariaLabel}
      data-echarts-ready={ready ? 'true' : 'false'}
      className={className ? `${heightClass} w-full ${className}` : `${heightClass} w-full`}
    />
  );
}
