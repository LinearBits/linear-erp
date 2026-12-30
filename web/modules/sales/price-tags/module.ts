import {
  HouseIcon,
  LayoutTemplateIcon,
  PackageIcon,
  PenToolIcon,
  PrinterIcon,
  TagIcon,
  TagsIcon,
} from 'lucide-react';
import { defineModule } from '@linearbits/sdk';

/**
 * PriceTag Studio (imported from the standalone linear-tools app): a React
 * Flow design canvas for price tags, shelf labels, promo signs, hang tags and
 * retail ads, with template galleries, a product list (CSV, photos, or the
 * ERP Catalog), and PDF/PNG/SVG/ZIP/label-printer export. Projects save locally
 * and sync via the host's account storage when signed in.
 */
export default defineModule({
  id: 'price-tags',
  suite: 'commerce',
  title: 'PriceTag Studio',
  description:
    'Design price tags, shelf labels, promo signs and retail ads, bind them to products, and print or export them.',
  icon: TagsIcon,
  category: 'Sales',
  order: 80,
  backendModules: [],
  pages: [
    {
      path: '',
      title: 'Dashboard',
      permission: 'products:view',
      icon: HouseIcon,
      load: () => import('./pages/DashboardPage'),
    },
    {
      path: 'editor',
      title: 'Studio',
      permission: 'products:view',
      icon: PenToolIcon,
      load: () => import('./pages/EditorPage'),
    },
    {
      path: 'templates',
      title: 'Templates',
      permission: 'products:view',
      icon: LayoutTemplateIcon,
      load: () => import('./pages/TemplatesPage'),
    },
    {
      path: 'labels',
      title: 'Labels',
      permission: 'products:view',
      icon: TagIcon,
      load: () => import('./pages/LabelsPage'),
    },
    {
      path: 'products',
      title: 'Products',
      permission: 'products:view',
      icon: PackageIcon,
      load: () => import('./pages/ProductsPage'),
    },
    {
      path: 'export',
      title: 'Print & export',
      permission: 'products:view',
      icon: PrinterIcon,
      load: () => import('./pages/ExportPage'),
    },
  ],
});
