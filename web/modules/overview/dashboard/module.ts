import {
  LayoutDashboardIcon,
  ShieldCheckIcon,
  SlidersHorizontalIcon,
  Wand2Icon,
} from 'lucide-react';
import { defineModule } from '@linearbits/sdk';

/**
 * Dashboard (linear-erp `domains/dashboard`, the tenant home). The landing
 * page is a widget board the viewer arranges (shown, hidden, ordered; kept per
 * browser and workspace) over the home figures for a chosen period. Advisors
 * are the rule-based checks: stock to reorder, invoices past due, payroll,
 * contracts running out, and approvals waiting.
 */
export default defineModule({
  id: 'dashboard',
  suite: 'analytics',
  title: 'Dashboard',
  description:
    'Takings, best sellers, payment methods and stock to reorder, plus advisors that flag what needs a look today.',
  icon: LayoutDashboardIcon,
  category: 'Overview',
  order: 0,
  backendModules: ['core_dashboard'],
  pages: [
    {
      path: '',
      title: 'Dashboard',
      permission: 'dashboard:view',
      icon: LayoutDashboardIcon,
      load: () => import('./pages/DashboardPage'),
    },
    {
      path: 'advisors',
      title: 'Advisors',
      permission: 'dashboard:view',
      icon: ShieldCheckIcon,
      load: () => import('./pages/AdvisorsPage'),
    },
    {
      path: 'designer',
      title: 'Designer',
      permission: 'dashboard:view',
      icon: SlidersHorizontalIcon,
      load: () => import('./pages/DashboardDesignerPage'),
    },
    {
      path: 'widget-builder',
      title: 'Widget builder',
      permission: 'settings:configure',
      icon: Wand2Icon,
      load: () => import('./pages/WidgetBuilderPage'),
    },
  ],
});
