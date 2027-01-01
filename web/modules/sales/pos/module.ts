import {
  CalendarCheckIcon,
  ChefHatIcon,
  CoinsIcon,
  MonitorIcon,
  MonitorSmartphoneIcon,
  ReceiptIcon,
  ReceiptTextIcon,
  ScaleIcon,
  ShieldCheckIcon,
  ShoppingBagIcon,
  ShoppingCartIcon,
  StoreIcon,
  TabletIcon,
  UsersIcon,
  WalletIcon,
} from 'lucide-react';
import { defineModule } from '@linearbits/sdk';
import {
  cashReasonsSurface,
  modifierGroupsSurface,
  modifierOptionsSurface,
  receiptTemplatesSurface,
  registersSurface,
  terminalConfigsSurface,
} from './surfaces/catalogSurfaces';
import {
  cashierLedgerSurface,
  cashMovementsSurface,
  parkedOrdersSurface,
  saleItemsSurface,
  salePromotionClaimsSurface,
  sessionsSurface,
} from './lib/surfaces';

/**
 * Point of sale (linear-erp `domains/pos`). The till (Sell) rings a sale on an
 * open cashier session through `processSaleTransaction` (discounts, split
 * tender, parked carts, returns, receipts); Open tills pays cash in and out
 * and closes a till on its count; the rest is the back office. A step over
 * the cashier's limit (a discount, a refund, cash back on a card sale) asks a
 * manager: their PIN or sign-in at the till, or a remote request a manager
 * answers on Till approvals (`lib/approval.ts`).
 * Sell and the paired terminal share one full-window register
 * (`components/RegisterScreen.tsx`): the order, number pad and ways to pay on
 * the start side (left in LTR), products on the other; goods with a weight,
 * volume or length unit sell by the amount (`lib/measured.ts`). Without a
 * connection it prices from
 * the last server price, else the catalog's, and queues the sale; the server
 * prices it again when it syncs (`lib/useTillPricing.ts`).
 * The customer display follows a Sell screen in the same browser over a
 * `BroadcastChannel`; Live tills is the admin display.
 */
export default defineModule({
  id: 'pos',
  suite: 'commerce',
  title: 'Point of sale',
  description: 'The till, open cashier sessions, the end of day, registers, and paired terminals.',
  icon: StoreIcon,
  category: 'Sales',
  order: 15,
  backendModules: ['pos'],
  pages: [
    {
      path: 'sell',
      title: 'Sell',
      group: 'Floor & Till',
      permission: 'sale:create',
      icon: ShoppingCartIcon,
      backendModules: ['sales'],
      load: () => import('./pages/SellPage'),
    },
    {
      path: 'tills',
      title: 'Open tills',
      group: 'Floor & Till',
      permission: 'cashier_sessions:view',
      icon: WalletIcon,
      load: () => import('./pages/TillsPage'),
    },
    {
      path: 'live',
      title: 'Live tills',
      group: 'Floor & Till',
      permission: 'cashier_sessions:view',
      icon: MonitorIcon,
      load: () => import('./pages/LiveTillsPage'),
    },
    {
      path: 'approvals',
      title: 'Till approvals',
      group: 'Floor & Till',
      permission: 'pos:approve',
      icon: ShieldCheckIcon,
      load: () => import('./pages/TillApprovalsPage'),
    },
    {
      path: 'customer-display',
      title: 'Customer display',
      group: 'Floor & Till',
      permission: 'pos:access',
      icon: TabletIcon,
      load: () => import('./pages/CustomerDisplayPage'),
    },
    {
      path: 'sales',
      title: 'Sales',
      group: 'Close & Reports',
      permission: 'sales:view',
      icon: ReceiptIcon,
      backendModules: ['sales'],
      load: () => import('./pages/SalesLedgerPage'),
    },
    {
      path: 'end-of-day',
      title: 'End of day',
      group: 'Close & Reports',
      permission: 'end_of_day_reports:view',
      icon: CalendarCheckIcon,
      load: () => import('./pages/EndOfDayPage'),
    },
    {
      path: 'reconciliation',
      title: 'Reconciliation history',
      group: 'Close & Reports',
      permission: 'end_of_day_snapshots:view',
      icon: ScaleIcon,
      load: () => import('./pages/ReconciliationPage'),
    },
    {
      path: 'tips',
      title: 'Tips report',
      group: 'Close & Reports',
      permission: 'tip_entries:view',
      icon: CoinsIcon,
      backendModules: ['tips'],
      load: () => import('./pages/TipsReportPage'),
    },
    {
      path: 'receipt-preview',
      title: 'Receipt preview',
      group: 'Setup',
      permission: 'receipt_templates:view',
      icon: ReceiptTextIcon,
      backendModules: ['sales'],
      load: () => import('./pages/ReceiptPreviewPage'),
    },
    {
      path: 'staff',
      title: 'Till staff',
      group: 'Setup',
      permission: 'pos:manage',
      icon: UsersIcon,
      load: () => import('./pages/TillStaffPage'),
    },
    {
      path: 'devices',
      title: 'Device pairing',
      group: 'Setup',
      permission: 'pos:manage',
      icon: MonitorSmartphoneIcon,
      backendModules: ['pos_session'],
      load: () => import('./pages/DevicesPage'),
    },
    {
      path: 'kds',
      title: 'Kitchen display',
      group: 'Channels',
      permission: 'pos:access',
      icon: ChefHatIcon,
      load: () => import('./pages/KdsPage'),
    },
    {
      path: 'online-ordering',
      title: 'Online ordering',
      group: 'Channels',
      permission: 'pos:configure',
      icon: ShoppingBagIcon,
      load: () => import('./pages/OnlineOrderingPage'),
    },
  ],
  entities: [
    { ...sessionsSurface, group: 'Floor & Till' },
    { ...cashMovementsSurface, group: 'Floor & Till' },
    { ...cashierLedgerSurface, group: 'Close & Reports' },
    { ...parkedOrdersSurface, group: 'Floor & Till' },
    { ...registersSurface, group: 'Setup' },
    { ...terminalConfigsSurface, group: 'Setup' },
    { ...cashReasonsSurface, group: 'Setup' },
    { ...modifierGroupsSurface, group: 'Setup' },
    { ...modifierOptionsSurface, group: 'Setup' },
    { ...receiptTemplatesSurface, group: 'Setup' },
    { ...saleItemsSurface, group: 'Close & Reports' },
    { ...salePromotionClaimsSurface, group: 'Close & Reports' },
  ],
});
