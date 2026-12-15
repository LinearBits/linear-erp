import { House, LayoutTemplate, Package, PenTool, Printer, Tag, Tags } from 'lucide-react';
import { defineModule } from '@linearbits/sdk';

/**
 * PriceTag Studio (imported from the standalone linear-tools app): a React
 * Flow design canvas for price tags, shelf labels, promo signs, hang tags and
 * retail ads, with template galleries, a product list (CSV, photos, or the
 * ERP Catalog), and PDF/PNG/SVG/ZIP/label-printer export. Projects live in
 * this browser, so the module needs no backend.
 */
export default defineModule({
  id: 'price-tags',
  suite: 'commerce',
  title: 'PriceTag Studio',
  description:
    'Design price tags, shelf labels, promo signs and retail ads, bind them to products, and print or export them.',
  icon: Tags,
  category: 'Sales',
  order: 80,
  backendModules: [],
  pages: [
    {
      path: '',
      title: 'Dashboard',
      icon: House,
      load: () => import('./pages/DashboardPage'),
    },
    {
      path: 'editor',
      title: 'Studio',
      icon: PenTool,
      load: () => import('./pages/EditorPage'),
    },
    {
      path: 'templates',
      title: 'Templates',
      icon: LayoutTemplate,
      load: () => import('./pages/TemplatesPage'),
    },
    {
      path: 'labels',
      title: 'Labels',
      icon: Tag,
      load: () => import('./pages/LabelsPage'),
    },
    {
      path: 'products',
      title: 'Products',
      icon: Package,
      load: () => import('./pages/ProductsPage'),
    },
    {
      path: 'export',
      title: 'Print & export',
      icon: Printer,
      load: () => import('./pages/ExportPage'),
    },
  ],
});
