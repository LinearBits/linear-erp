import { useScreenPref } from '@erp/hooks/useScreenPref';

export interface DashboardDisplay {
  /** Daily trend charts on the revenue and sales widgets, and sparklines on the figures. */
  readonly charts: boolean;
  readonly setCharts: (on: boolean) => void;
  /** Change against the previous period on the figures and the revenue widget. */
  readonly comparisons: boolean;
  readonly setComparisons: (on: boolean) => void;
}

/** The viewer's display choices for the dashboard, remembered with the screen's layout. */
export function useDashboardDisplay(): DashboardDisplay {
  const [charts, setCharts] = useScreenPref<boolean>('charts', true);
  const [comparisons, setComparisons] = useScreenPref<boolean>('compare', true);
  return { charts, setCharts, comparisons, setComparisons };
}
