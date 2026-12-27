import { useEffect, useRef } from 'react';
import { useTemplateGalleryActions, useTemplateLibrary } from '@/lib/templates';
import { useToast } from '@linearbits/sdk/ui';
import type { DashboardPeriod } from '../lib/dashboardData';
import type { DashboardLayout } from '../lib/dashboardLayout';
import {
  DASHBOARD_TEMPLATES,
  layoutFromTemplate,
  type DashboardTemplate,
  type DashboardTemplatePayload,
} from '../lib/dashboardTemplates';
import type { DashboardDisplay } from './useDashboardDisplay';

/** The dashboard on screen: everything a template can set, and how to set it. */
export interface DashboardBoard {
  readonly layout: DashboardLayout;
  readonly updateLayout: (change: (layout: DashboardLayout) => DashboardLayout) => void;
  readonly period: DashboardPeriod;
  readonly setPeriod: (period: DashboardPeriod) => void;
  readonly display: DashboardDisplay;
}

/** The ready dashboards and the person's own, and using one with an Undo. */
export function useDashboardTemplates(board: DashboardBoard) {
  const toast = useToast();
  const view = useTemplateLibrary<DashboardTemplatePayload>(
    'erp',
    'dashboards',
    DASHBOARD_TEMPLATES,
  );
  const gallery = useTemplateGalleryActions(view);
  // An Undo is pressed later, maybe on another page: null once the dashboard is gone.
  const latest = useRef<DashboardBoard | null>(board);
  useEffect(() => {
    latest.current = board;
    return () => {
      latest.current = null;
    };
  }, [board]);

  const use = (template: DashboardTemplate) => {
    const { layout, updateLayout, period, setPeriod, display } = board;
    const { charts, comparisons } = display;
    const { payload } = template;
    updateLayout(() => layoutFromTemplate(payload));
    if (payload.period && payload.period !== period) setPeriod(payload.period);
    if (payload.charts !== undefined) display.setCharts(payload.charts);
    if (payload.comparisons !== undefined) display.setComparisons(payload.comparisons);
    view.library.markUsed(template.id);
    toast.push(`Your dashboard now follows “${template.title}”`, 'success', {
      label: 'Undo',
      onClick: () => {
        updateLayout(() => layout);
        display.setCharts(charts);
        display.setComparisons(comparisons);
        // The period lives in the address, which is another page's once they left.
        if (payload.period && payload.period !== period) latest.current?.setPeriod(period);
      },
    });
  };

  return { view, gallery, use };
}
