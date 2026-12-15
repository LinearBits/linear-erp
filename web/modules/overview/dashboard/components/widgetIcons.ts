import {
  BarChart3,
  BellRing,
  CreditCard,
  Gauge,
  HandCoins,
  PackageSearch,
  ReceiptText,
  TrendingUp,
  Trophy,
  Zap,
  type LucideIcon,
} from 'lucide-react';
import type { DashboardWidgetId } from '../lib/dashboardLayout';

export const WIDGET_ICONS: Readonly<Record<DashboardWidgetId, LucideIcon>> = {
  kpis: Gauge,
  revenue: TrendingUp,
  'sales-count': BarChart3,
  'best-sellers': Trophy,
  attention: BellRing,
  tenders: CreditCard,
  'latest-sales': ReceiptText,
  'low-stock': PackageSearch,
  receivables: HandCoins,
  shortcuts: Zap,
};
