import { useState } from 'react';
import {
  ArrowRightIcon,
  BoxesIcon,
  LandmarkIcon,
  RotateCcwIcon,
  ShoppingCartIcon,
  UsersIcon,
} from 'lucide-react';
import { Link } from 'react-router-dom';
import { cn } from '@/lib/utils/cn';
import { LandingFeedbackBadge } from '@/shell/landing/LandingPrimitives';
import { ERP_PATHS } from '@erp/erpPaths';

type WorkflowAction = 'pos' | 'transfer' | 'po' | 'payroll';

interface JournalEntryLine {
  readonly account: string;
  readonly side: 'DR' | 'CR';
  readonly amount: string;
}

interface WorkflowState {
  stockA: number;
  stockB: number;
  cash: number;
  ledgerEntries: number;
  hookFired: string;
  lastEvent: string;
  journals: readonly JournalEntryLine[];
  active: WorkflowAction | null;
}

const INITIAL: WorkflowState = {
  stockA: 84,
  stockB: 30,
  cash: 12400,
  ledgerEntries: 14,
  hookFired: 'Ready · Waiting for transaction',
  lastEvent: 'Click any transaction to watch Inventory, Cash, and General Ledger update together.',
  journals: [
    { account: '1010 · Operating Cash', side: 'DR', amount: '$12,400.00' },
    { account: '1200 · Merchandise Inventory', side: 'DR', amount: '114 units' },
    { account: '3000 · Opening Equity', side: 'CR', amount: 'Balanced' },
  ],
  active: null,
};

export function ErpLiveWorkflowDemo({ signedIn }: { readonly signedIn: boolean }) {
  const [state, setState] = useState<WorkflowState>(INITIAL);

  const run = (action: WorkflowAction) => {
    setState((prev) => {
      if (action === 'pos') {
        return {
          ...prev,
          stockA: Math.max(0, prev.stockA - 3),
          cash: prev.cash + 360,
          ledgerEntries: prev.ledgerEntries + 1,
          active: action,
          hookFired: 'action.pos.checkout · rule passed',
          lastEvent:
            'POS Sale posted · Store A stock −3 · Cash +$360 · Double-entry revenue balanced.',
          journals: [
            { account: '1010 · Cash Drawer (Store A)', side: 'DR', amount: '+$360' },
            { account: '4000 · Retail Sales Revenue', side: 'CR', amount: '+$360' },
            { account: '5010 · Cost of Goods Sold', side: 'DR', amount: '3 units' },
          ],
        };
      }
      if (action === 'transfer') {
        return {
          ...prev,
          stockA: Math.max(0, prev.stockA - 10),
          stockB: prev.stockB + 10,
          ledgerEntries: prev.ledgerEntries + 1,
          active: action,
          hookFired: 'record.stock_transfer.create · branch sync',
          lastEvent: 'Stock Transfer #T-904 · Warehouse A −10 → Store B +10 · Audit log recorded.',
          journals: [
            { account: '1202 · Inventory (Store B)', side: 'DR', amount: '+10 units' },
            { account: '1201 · Inventory (Warehouse A)', side: 'CR', amount: '−10 units' },
            { account: 'Audit · Transfer #T-904', side: 'DR', amount: 'Verified' },
          ],
        };
      }
      if (action === 'po') {
        return {
          ...prev,
          stockA: prev.stockA + 40,
          ledgerEntries: prev.ledgerEntries + 1,
          active: action,
          hookFired: 'record.goods_receipt.create · 3-way matched',
          lastEvent: 'PO #PO-219 received · Warehouse A +40 units · Accounts Payable matched.',
          journals: [
            { account: '1201 · Inventory (Warehouse A)', side: 'DR', amount: '+40 units' },
            { account: '2010 · Accounts Payable (GRNI)', side: 'CR', amount: 'Matched' },
            { account: 'PO · Receipt #PO-219', side: 'DR', amount: '3-way OK' },
          ],
        };
      }
      return {
        ...prev,
        cash: Math.max(0, prev.cash - 2100),
        ledgerEntries: prev.ledgerEntries + 1,
        active: action,
        hookFired: 'action.payroll.disburse · approved run',
        lastEvent:
          'Payroll run approved · Cash −$2,100 · Payroll & Tax journals posted automatically.',
        journals: [
          { account: '6100 · Wages & Salaries Expense', side: 'DR', amount: '$1,740' },
          { account: '2150 · Payroll Tax Withholding', side: 'DR', amount: '$360' },
          { account: '1010 · Operating Cash', side: 'CR', amount: '−$2,100' },
        ],
      };
    });
  };

  return (
    <div className="lb-stage" data-testid="erp-live-workflow-demo">
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border-muted bg-surface-75 px-4 py-3">
        <div>
          <span className="inline-flex items-center gap-1.5 text-xs font-semibold text-foreground">
            <BoxesIcon className="size-3.5 text-accent" aria-hidden="true" />
            Live Linear ERP Sync Preview
          </span>
          <p className="font-mono text-xs text-foreground-lighter">{state.hookFired}</p>
        </div>
        <button
          tabIndex={0}
          type="button"
          onClick={() => setState(INITIAL)}
          className="inline-flex items-center gap-1 rounded-md px-2 py-1 text-xs font-medium text-foreground-light hover:bg-surface-200 hover:text-foreground"
        >
          <RotateCcwIcon className="size-3" aria-hidden="true" />
          Reset
        </button>
      </div>

      <div className="flex flex-1 flex-col justify-between gap-3.5 p-4 sm:p-5">
        <div className="space-y-3.5">
          <div className="grid grid-cols-3 gap-2">
            <div className="flex flex-col justify-between rounded-lg border border-border-default bg-surface-75 p-3">
              <p className="text-xs font-medium text-foreground-lighter">Store A / B Stock</p>
              <div>
                <p className="mt-1 text-base font-bold tabular-nums text-foreground">
                  {state.stockA} / {state.stockB}
                </p>
                <p className="text-xs text-foreground-light">Multi-location</p>
              </div>
            </div>
            <div className="flex flex-col justify-between rounded-lg border border-border-default bg-surface-75 p-3">
              <p className="text-xs font-medium text-foreground-lighter">Cash Balance</p>
              <div>
                <p className="mt-1 text-base font-bold tabular-nums text-foreground">
                  ${state.cash.toLocaleString()}
                </p>
                <p className="text-xs text-foreground-light">Live treasury</p>
              </div>
            </div>
            <div className="flex flex-col justify-between rounded-lg border border-border-default bg-surface-75 p-3">
              <p className="text-xs font-medium text-foreground-lighter">Ledger Journals</p>
              <div>
                <p className="mt-1 text-base font-bold tabular-nums text-accent">
                  #{state.ledgerEntries}
                </p>
                <p className="text-xs text-foreground-light">Balanced</p>
              </div>
            </div>
          </div>

          <div
            className="grid grid-cols-2 gap-2"
            role="group"
            aria-label="Simulate ERP transactions"
          >
            {(
              [
                { id: 'pos', label: 'POS Sale (+$360)', icon: ShoppingCartIcon },
                { id: 'transfer', label: 'Transfer Stock (10)', icon: BoxesIcon },
                { id: 'po', label: 'Receive PO (+40)', icon: LandmarkIcon },
                { id: 'payroll', label: 'Run Payroll', icon: UsersIcon },
              ] as const
            ).map((btn) => {
              const Icon = btn.icon;
              return (
                <button
                  tabIndex={0}
                  key={btn.id}
                  type="button"
                  onClick={() => run(btn.id)}
                  className={cn(
                    'lb-btn lb-btn--sm justify-start',
                    state.active === btn.id ? 'lb-btn--primary' : 'lb-btn--ghost',
                  )}
                >
                  <Icon className="size-3.5 shrink-0" aria-hidden="true" />
                  <span>{btn.label}</span>
                </button>
              );
            })}
          </div>

          <div className="space-y-1.5" aria-label="Latest double-entry journal postings">
            <p className="text-xs font-semibold text-foreground-light">
              Double-entry journal lines
            </p>
            {state.journals.map((line) => (
              <div key={`${line.account}-${line.side}`} className="erp-journal-row">
                <span className="truncate font-mono text-foreground">{line.account}</span>
                <span className="lb-tint-pill font-mono">{line.side}</span>
                <span className="font-mono font-semibold tabular-nums text-foreground">
                  {line.amount}
                </span>
              </div>
            ))}
          </div>

          <LandingFeedbackBadge className="w-full" tone={state.active ? 'success' : 'info'}>
            {state.lastEvent}
          </LandingFeedbackBadge>
        </div>

        <div className="flex flex-wrap items-center justify-between gap-2 border-t border-border-muted pt-3 text-xs">
          <Link
            to={ERP_PATHS.publicProduct}
            className="font-medium text-foreground-light hover:text-foreground"
          >
            Explore all ERP modules
          </Link>
          <Link
            to={signedIn ? ERP_PATHS.workspace : ERP_PATHS.publicPricing}
            className="inline-flex items-center gap-1 font-semibold text-accent hover:underline"
          >
            {signedIn ? 'Open ERP Workspace' : 'Compare ERP plans'}
            <ArrowRightIcon className="size-3.5" aria-hidden="true" />
          </Link>
        </div>
      </div>
    </div>
  );
}
