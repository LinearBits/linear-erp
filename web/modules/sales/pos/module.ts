import {
  CalendarCheck,
  ChefHat,
  Coins,
  Monitor,
  MonitorSmartphone,
  Receipt,
  ReceiptText,
  Scale,
  ShieldCheck,
  ShoppingCart,
  Store,
  Tablet,
  Wallet,
} from 'lucide-react';
import { defineModule } from '@linearbits/sdk';
import {
  cashReasonsSurface,
  modifierGroupsSurface,
  modifierOptionsSurface,
  receiptTemplatesSurface,
  registersSurface,
  terminalConfigsSurface,
} from './catalogSurfaces';
import {
  cashierLedgerSurface,
  cashMovementsSurface,
  parkedOrdersSurface,
  saleItemsSurface,
  salePromotionClaimsSurface,
  sessionsSurface,
} from './surfaces';

/**
 * Point of sale (linear-erp `domains/pos`). The till (Sell) rings a sale on an
 * open cashier session through `processSaleTransaction` (discounts, split
 * tender, parked carts, returns, receipts); Open tills pays cash in and out
 * and closes a till on its count; the rest is the back office. A step over
 * the cashier's limit (a discount, a refund, cash back on a card sale) asks a
 * manager: their PIN or sign-in at the till, or a remote request a manager
 * answers on Till approvals (`lib/approval.ts`).
 * The customer display follows a Sell screen in the same browser over a
 * `BroadcastChannel`; Live tills is the admin display. The offline terminal
 * shell stays in the POS app on a paired device.
 */
export default defineModule({
  id: 'pos',
  suite: 'commerce',
  title: 'Point of sale',
  description: 'The till, open cashier sessions, the end of day, registers, and paired terminals.',
  icon: Store,
  category: 'Sales',
  order: 15,
  backendModules: ['pos'],
  pages: [
    {
      path: 'sell',
      title: 'Sell',
      permission: 'sale:create',
      icon: ShoppingCart,
      backendModules: ['sales'],
      load: () => import('./pages/SellPage'),
    },
    {
      path: 'tills',
      title: 'Open tills',
      permission: 'cashier_sessions:view',
      icon: Wallet,
      load: () => import('./pages/TillsPage'),
    },
    {
      path: 'live',
      title: 'Live tills',
      permission: 'cashier_sessions:view',
      icon: Monitor,
      load: () => import('./pages/LiveTillsPage'),
    },
    {
      path: 'approvals',
      title: 'Till approvals',
      permission: 'pos:approve',
      icon: ShieldCheck,
      load: () => import('./pages/TillApprovalsPage'),
    },
    {
      path: 'customer-display',
      title: 'Customer display',
      permission: 'pos:access',
      icon: Tablet,
      load: () => import('./pages/CustomerDisplayPage'),
    },
    {
      path: 'sales',
      title: 'Sales',
      permission: 'sales:view',
      icon: Receipt,
      backendModules: ['sales'],
      load: () => import('./pages/SalesLedgerPage'),
    },
    {
      path: 'end-of-day',
      title: 'End of day',
      permission: 'end_of_day_reports:view',
      icon: CalendarCheck,
      load: () => import('./pages/EndOfDayPage'),
    },
    {
      path: 'reconciliation',
      title: 'Reconciliation history',
      permission: 'end_of_day_snapshots:view',
      icon: Scale,
      load: () => import('./pages/ReconciliationPage'),
    },
    {
      path: 'tips',
      title: 'Tips report',
      permission: 'tip_entries:view',
      icon: Coins,
      backendModules: ['tips'],
      load: () => import('./pages/TipsReportPage'),
    },
    {
      path: 'receipt-preview',
      title: 'Receipt preview',
      permission: 'receipt_templates:view',
      icon: ReceiptText,
      backendModules: ['sales'],
      load: () => import('./pages/ReceiptPreviewPage'),
    },
    {
      path: 'devices',
      title: 'Device pairing',
      permission: 'pos:manage',
      icon: MonitorSmartphone,
      backendModules: ['pos_session'],
      load: () => import('./pages/DevicesPage'),
    },
    {
      path: 'kds',
      title: 'Kitchen display',
      permission: 'pos:access',
      icon: ChefHat,
      load: () => import('./pages/KdsPage'),
    },
  ],
  entities: [
    sessionsSurface,
    cashMovementsSurface,
    cashierLedgerSurface,
    parkedOrdersSurface,
    registersSurface,
    terminalConfigsSurface,
    cashReasonsSurface,
    modifierGroupsSurface,
    modifierOptionsSurface,
    receiptTemplatesSurface,
    saleItemsSurface,
    salePromotionClaimsSurface,
  ],
});
