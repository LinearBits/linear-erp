import {
  BarChart3Icon,
  BellRingIcon,
  CreditCardIcon,
  GaugeIcon,
  HandCoinsIcon,
  PackageSearchIcon,
  ReceiptTextIcon,
  TrendingUpIcon,
  TrophyIcon,
  ZapIcon,
  type LucideIcon,
} from 'lucide-react';
import type { DashboardWidgetId } from '../lib/dashboardLayout';

export const WIDGET_ICONS: Readonly<Record<DashboardWidgetId, LucideIcon>> = {
  kpis: GaugeIcon,
  revenue: TrendingUpIcon,
  'sales-count': BarChart3Icon,
  'best-sellers': TrophyIcon,
  attention: BellRingIcon,
  tenders: CreditCardIcon,
  'latest-sales': ReceiptTextIcon,
  'low-stock': PackageSearchIcon,
  receivables: HandCoinsIcon,
  shortcuts: ZapIcon,
};
