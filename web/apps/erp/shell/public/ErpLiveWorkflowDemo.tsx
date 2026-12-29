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

interface WorkflowState {
  stockA: number;
  stockB: number;
  cash: number;
  ledgerEntries: number;
  lastEvent: string;
  active: WorkflowAction | null;
}

const INITIAL: WorkflowState = {
  stockA: 84,
  stockB: 30,
  cash: 12400,
  ledgerEntries: 14,
  lastEvent: 'Click any transaction to watch Inventory, Cash, and General Ledger update together.',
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
          lastEvent:
            'POS Sale posted · Store A stock −3 · Cash +$360 · Double-entry revenue balanced.',
        };
      }
      if (action === 'transfer') {
        return {
          ...prev,
          stockA: Math.max(0, prev.stockA - 10),
          stockB: prev.stockB + 10,
          ledgerEntries: prev.ledgerEntries + 1,
          active: action,
          lastEvent: 'Stock Transfer #T-904 · Warehouse A −10 → Store B +10 · Audit log recorded.',
        };
      }
      if (action === 'po') {
        return {
          ...prev,
          stockA: prev.stockA + 40,
          ledgerEntries: prev.ledgerEntries + 1,
          active: action,
          lastEvent: 'PO #PO-219 received · Warehouse A +40 units · Accounts Payable matched.',
        };
      }
      return {
        ...prev,
        cash: Math.max(0, prev.cash - 2100),
        ledgerEntries: prev.ledgerEntries + 1,
        active: action,
        lastEvent:
          'Payroll run approved · Cash −$2,100 · Payroll & Tax journals posted automatically.',
      };
    });
  };

  return (
    <div className="lb-stage" data-testid="erp-live-workflow-demo">
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border-muted bg-surface-75 px-3.5 py-2.5">
        <span className="inline-flex items-center gap-1.5 text-xs font-semibold text-foreground">
          <BoxesIcon className="size-3.5 text-accent" aria-hidden="true" />
          Live Open ERP Sync Preview
        </span>
        <button
          tabIndex={0}
          type="button"
          onClick={() => setState(INITIAL)}
          className="inline-flex items-center gap-1 text-xs font-medium text-foreground-light hover:text-foreground"
        >
          <RotateCcwIcon className="size-3" aria-hidden="true" />
          Reset
        </button>
      </div>

      <div className="space-y-3.5 p-4 sm:p-5">
        <div className="grid grid-cols-3 gap-2">
          <div className="flex flex-col justify-between rounded-lg border border-border-default bg-surface-75 p-2.5">
            <p className="text-[12px] font-medium text-foreground-lighter">Store A / B Stock</p>
            <div>
              <p className="mt-1 text-base font-bold tabular-nums text-foreground">
                {state.stockA} / {state.stockB}
              </p>
              <p className="text-[12px] text-foreground-light">Multi-location</p>
            </div>
          </div>
          <div className="flex flex-col justify-between rounded-lg border border-border-default bg-surface-75 p-2.5">
            <p className="text-[12px] font-medium text-foreground-lighter">Cash Balance</p>
            <div>
              <p className="mt-1 text-base font-bold tabular-nums text-foreground">
                ${state.cash.toLocaleString()}
              </p>
              <p className="text-[12px] text-foreground-light">Live treasury</p>
            </div>
          </div>
          <div className="flex flex-col justify-between rounded-lg border border-border-default bg-surface-75 p-2.5">
            <p className="text-[12px] font-medium text-foreground-lighter">Ledger Journals</p>
            <div>
              <p className="mt-1 text-base font-bold tabular-nums text-accent">
                #{state.ledgerEntries}
              </p>
              <p className="text-[12px] text-foreground-light">Balanced</p>
            </div>
          </div>
        </div>

        <div className="grid grid-cols-2 gap-2" role="group" aria-label="Simulate ERP transactions">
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

        <LandingFeedbackBadge tone={state.active ? 'success' : 'info'}>
          {state.lastEvent}
        </LandingFeedbackBadge>

        <div className="flex flex-wrap items-center justify-between gap-2 border-t border-border-muted pt-3 text-xs">
          <Link
            to={ERP_PATHS.publicProduct}
            className="font-medium text-foreground-light hover:text-foreground"
          >
            Explore all ERP modules →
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
