import {
  BadgePercentIcon,
  FilePlus2Icon,
  FileTextIcon,
  FilterIcon,
  KanbanSquareIcon,
  PackageSearchIcon,
  ShapesIcon,
  ShoppingCartIcon,
  TagsIcon,
  TrendingUpIcon,
  TruckIcon,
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
  icon: ShoppingCartIcon,
  category: 'Sales',
  order: 10,
  pages: [
    {
      path: '',
      title: 'Overview',
      permission: 'quotations:view',
      icon: TrendingUpIcon,
      load: () => import('./pages/SalesOverviewPage'),
    },
    {
      path: 'quotation',
      title: 'Quotation',
      permission: 'quotations:view',
      icon: FileTextIcon,
      nav: false,
      load: () => import('./pages/QuotationDocumentPage'),
    },
    {
      path: 'order',
      title: 'Sales order',
      permission: 'sales_orders:view',
      icon: FileTextIcon,
      nav: false,
      load: () => import('./pages/OrderDocumentPage'),
    },
    {
      path: 'delivery',
      title: 'Delivery',
      permission: 'salesdelivery:view',
      icon: TruckIcon,
      nav: false,
      load: () => import('./pages/DeliveryPage'),
    },
    {
      path: 'invoice',
      title: 'Invoice',
      permission: 'invoices:view',
      icon: FileTextIcon,
      nav: false,
      load: () => import('./pages/InvoiceDocumentPage'),
    },
    {
      path: 'credit-note',
      title: 'Credit note',
      permission: 'invoices:view',
      icon: FileTextIcon,
      nav: false,
      load: () => import('./pages/CreditNoteDocumentPage'),
    },
    {
      path: 'pipeline',
      title: 'Pipeline',
      permission: 'quotations:view',
      icon: KanbanSquareIcon,
      load: () => import('./pages/PipelinePage'),
    },
    {
      path: 'promising',
      title: 'Order promising',
      permission: 'sales_orders:view',
      icon: PackageSearchIcon,
      backendModules: ['reports'],
      load: () => import('./pages/OrderPromisingPage'),
    },
    {
      path: 'compose',
      title: 'New document',
      permission: 'invoice:create',
      icon: FilePlus2Icon,
      load: () => import('./pages/OrderComposerPage'),
    },
    {
      path: 'coupon-usage',
      title: 'Coupon usage',
      permission: 'coupons:view',
      icon: BadgePercentIcon,
      load: () => import('./pages/CouponUsagePage'),
    },
    {
      path: 'audiences',
      title: 'Groups and segments',
      permission: 'customer_groups:view',
      icon: FilterIcon,
      load: () => import('./pages/AudiencesPage'),
    },
    {
      path: 'segment',
      title: 'Customer segment',
      permission: 'customer_segments:view',
      icon: ShapesIcon,
      nav: false,
      load: () => import('./pages/SegmentPage'),
    },
    {
      path: 'price-list',
      title: 'Price list products',
      permission: 'price_lists:view',
      icon: TagsIcon,
      nav: false,
      load: () => import('./pages/PriceListItemsPage'),
    },
  ],
  entities: [...DOCUMENT_SURFACES, recurringSurface, ...PRICING_SURFACES],
});
