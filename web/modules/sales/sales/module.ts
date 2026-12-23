import {
  BadgePercent,
  FilePlus2,
  FileText,
  Filter,
  KanbanSquare,
  PackageSearch,
  Shapes,
  ShoppingCart,
  Tags,
  TrendingUp,
  Truck,
} from 'lucide-react';
import { defineModule } from '@linearbits/sdk';
import { DOCUMENT_SURFACES } from './documentSurfaces';
import { PRICING_SURFACES } from './pricingSurfaces';
import { recurringSurface } from './recurringSurface';

/**
 * Sales (linear-erp `domains/sales`). Quotations, orders, and invoices carry
 * line items that only the ERP's document editors write, so their tables are
 * read-only here; their lifecycle steps (send, confirm, invoice, issue) are
 * row actions.
 */
export default defineModule({
  id: 'sales',
  suite: 'commerce',
  title: 'Sales',
  description:
    'Quotations, sales orders, and invoices, with the price lists, coupons, and customer groups behind them.',
  icon: ShoppingCart,
  category: 'Sales',
  order: 10,
  pages: [
    {
      path: '',
      title: 'Overview',
      permission: 'quotations:view',
      icon: TrendingUp,
      load: () => import('./pages/SalesOverviewPage'),
    },
    {
      path: 'quotation',
      title: 'Quotation',
      permission: 'quotations:view',
      icon: FileText,
      nav: false,
      load: () => import('./pages/QuotationDocumentPage'),
    },
    {
      path: 'order',
      title: 'Sales order',
      permission: 'sales_orders:view',
      icon: FileText,
      nav: false,
      load: () => import('./pages/OrderDocumentPage'),
    },
    {
      path: 'delivery',
      title: 'Delivery',
      permission: 'salesdelivery:view',
      icon: Truck,
      nav: false,
      load: () => import('./pages/DeliveryPage'),
    },
    {
      path: 'invoice',
      title: 'Invoice',
      permission: 'invoices:view',
      icon: FileText,
      nav: false,
      load: () => import('./pages/InvoiceDocumentPage'),
    },
    {
      path: 'credit-note',
      title: 'Credit note',
      permission: 'invoices:view',
      icon: FileText,
      nav: false,
      load: () => import('./pages/CreditNoteDocumentPage'),
    },
    {
      path: 'pipeline',
      title: 'Pipeline',
      permission: 'quotations:view',
      icon: KanbanSquare,
      load: () => import('./pages/PipelinePage'),
    },
    {
      path: 'promising',
      title: 'Order promising',
      permission: 'sales_orders:view',
      icon: PackageSearch,
      backendModules: ['reports'],
      load: () => import('./pages/OrderPromisingPage'),
    },
    {
      path: 'compose',
      title: 'New document',
      permission: 'invoice:create',
      icon: FilePlus2,
      load: () => import('./pages/OrderComposerPage'),
    },
    {
      path: 'coupon-usage',
      title: 'Coupon usage',
      permission: 'coupons:view',
      icon: BadgePercent,
      load: () => import('./pages/CouponUsagePage'),
    },
    {
      path: 'audiences',
      title: 'Groups and segments',
      permission: 'customer_groups:view',
      icon: Filter,
      load: () => import('./pages/AudiencesPage'),
    },
    {
      path: 'segment',
      title: 'Customer segment',
      permission: 'customer_segments:view',
      icon: Shapes,
      nav: false,
      load: () => import('./pages/SegmentPage'),
    },
    {
      path: 'price-list',
      title: 'Price list products',
      permission: 'price_lists:view',
      icon: Tags,
      nav: false,
      load: () => import('./pages/PriceListItemsPage'),
    },
  ],
  entities: [...DOCUMENT_SURFACES, recurringSurface, ...PRICING_SURFACES],
});
