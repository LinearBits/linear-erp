import { useState } from 'react';
import {
  BoxesIcon,
  CheckCircle2Icon,
  ClockIcon,
  FileSpreadsheetIcon,
  ShieldAlertIcon,
  ShoppingCartIcon,
  SlidersHorizontalIcon,
} from 'lucide-react';
import { cn } from '@/lib/utils/cn';

export type ErpPreviewScenarioId = 'pos' | 'po' | 'stock';
type PreviewTone = 'emerald' | 'amber' | 'coral';

interface JournalRow {
  readonly account: string;
  readonly side: 'DR' | 'CR';
  readonly amount: string;
}

interface ScenarioOutcome {
  readonly tone: PreviewTone;
  readonly verdict: string;
  readonly summary: string;
  readonly stockImpact: string;
  readonly ledgerImpact: string;
  readonly lines: readonly JournalRow[];
}

interface PreviewScenario {
  readonly id: ErpPreviewScenarioId;
  readonly label: string;
  readonly icon: typeof ShoppingCartIcon;
  readonly hookKey: string;
  readonly reference: string;
  readonly ruleToggleLabel: string;
  readonly activeRuleLabel: string;
  readonly defaultRuleLabel: string;
  readonly getOutcome: (ruleTriggered: boolean) => ScenarioOutcome;
}

const SCENARIOS: readonly PreviewScenario[] = [
  {
    id: 'pos',
    label: 'POS sale',
    icon: ShoppingCartIcon,
    hookKey: 'action.pos.checkout',
    reference: 'POS #892 · Store A · $360.00',
    ruleToggleLabel: 'Test 32% margin override',
    defaultRuleLabel: '8% discount · Within 15% cashier limit',
    activeRuleLabel: '32% override · Exceeds 20% margin floor',
    getOutcome: (triggered) =>
      triggered
        ? {
            tone: 'coral',
            verdict: 'Refused (422) · Zero writes',
            summary: 'The rule stops below-margin overrides inside the transaction.',
            stockImpact: 'Store A: 84 → 84 units',
            ledgerImpact: 'Cash: unchanged',
            lines: [
              { account: 'Rule · pos.discount_floor', side: 'CR', amount: 'Blocked' },
              { account: 'Audit · Override attempt', side: 'DR', amount: 'Logged' },
            ],
          }
        : {
            tone: 'emerald',
            verdict: 'Posted & balanced',
            summary: 'Checkout updates store inventory and posts balanced ledger lines.',
            stockImpact: 'Store A: 84 → 81 units',
            ledgerImpact: 'Cash: +$360.00',
            lines: [
              { account: '1010 · Operating Cash', side: 'DR', amount: '$360.00' },
              { account: '4000 · Retail Sales', side: 'CR', amount: '$360.00' },
              { account: '1200 · Store A Inventory', side: 'CR', amount: '−3 units' },
            ],
          },
  },
  {
    id: 'po',
    label: 'Purchase order',
    icon: FileSpreadsheetIcon,
    hookKey: 'record.purchase_order.create',
    reference: 'PO #4108 · Restock · $7,800.00',
    ruleToggleLabel: 'Tighten approval limit to $5,000',
    defaultRuleLabel: 'Approval limit: $10,000',
    activeRuleLabel: 'Approval limit: $5,000 (live rule change)',
    getOutcome: (triggered) =>
      triggered
        ? {
            tone: 'amber',
            verdict: 'Approval gate · Finance Director',
            summary: 'Order pauses cleanly for Finance approval; no stock or AP posted yet.',
            stockImpact: 'Warehouse A: pending receipt',
            ledgerImpact: 'Status: awaiting approval',
            lines: [
              { account: 'status · pending_approval', side: 'DR', amount: '$7,800.00' },
              { account: 'approver · finance_director', side: 'CR', amount: '2-person' },
            ],
          }
        : {
            tone: 'emerald',
            verdict: 'Auto-approved · Net 30 filled',
            summary: 'Under $10,000, the rule fills supplier terms and releases the order.',
            stockImpact: 'Warehouse A: +40 on order',
            ledgerImpact: 'Terms: Net 30',
            lines: [
              { account: 'payment_terms · Net 30', side: 'DR', amount: 'Auto-filled' },
              { account: 'cost_center · OPS-NORTH', side: 'CR', amount: '$7,800.00' },
            ],
          },
  },
  {
    id: 'stock',
    label: 'Stock write-off',
    icon: BoxesIcon,
    hookKey: 'record.stock_adjustment.create',
    reference: 'STK #412 · Cycle count · $720.00',
    ruleToggleLabel: 'Lower audit threshold to $500',
    defaultRuleLabel: 'Variance threshold: $1,000',
    activeRuleLabel: 'Quarter-end threshold: $500',
    getOutcome: (triggered) =>
      triggered
        ? {
            tone: 'amber',
            verdict: 'Held for Controller review',
            summary: 'Variances over $500 wait for sign-off before adjusting inventory value.',
            stockImpact: 'Warehouse A: recount hold',
            ledgerImpact: 'GL posting: deferred',
            lines: [
              { account: 'status · awaiting_controller', side: 'DR', amount: '$720.00' },
              { account: 'audit · Blind recount', side: 'CR', amount: 'Required' },
            ],
          }
        : {
            tone: 'emerald',
            verdict: 'Posted to inventory & ledger',
            summary: 'Count variance posts directly to shrinkage and updates branch stock.',
            stockImpact: 'Warehouse A: 84 → 78 units',
            ledgerImpact: 'Shrinkage: $720.00',
            lines: [
              { account: '5190 · Shrinkage Expense', side: 'DR', amount: '$720.00' },
              { account: '1201 · Warehouse Inventory', side: 'CR', amount: '$720.00' },
            ],
          },
  },
];

export function ErpOperationPreview() {
  const [scenarioId, setScenarioId] = useState<ErpPreviewScenarioId>('pos');
  const [ruleTriggered, setRuleTriggered] = useState(false);

  const scenario = SCENARIOS.find((item) => item.id === scenarioId) ?? SCENARIOS[0]!;
  const outcome = scenario.getOutcome(ruleTriggered);

  const onSelectScenario = (nextId: ErpPreviewScenarioId) => {
    setScenarioId(nextId);
    setRuleTriggered(false);
  };

  return (
    <div
      className="erp-preview"
      data-testid="erp-operation-preview"
      data-tone={outcome.tone}
      aria-label="Interactive Linear ERP transaction and rule preview"
    >
      <div className="erp-preview__head">
        <div className="erp-preview__tabs" role="tablist" aria-label="Sample ERP operations">
          {SCENARIOS.map((item) => {
            const Icon = item.icon;
            const selected = item.id === scenario.id;
            return (
              <button
                key={item.id}
                type="button"
                role="tab"
                tabIndex={0}
                aria-selected={selected}
                aria-controls="erp-preview-panel"
                onClick={() => onSelectScenario(item.id)}
                className="erp-preview__tab"
              >
                <Icon className="size-3.5 shrink-0" aria-hidden="true" />
                <span>{item.label}</span>
              </button>
            );
          })}
        </div>
        <span className="erp-preview__hook">{scenario.hookKey}</span>
      </div>

      <div id="erp-preview-panel" role="tabpanel" className="erp-preview__body">
        <div className="erp-preview__event">
          <div>
            <p className="erp-preview__ref">{scenario.reference}</p>
            <p className="erp-preview__rule-note">
              {ruleTriggered ? scenario.activeRuleLabel : scenario.defaultRuleLabel}
            </p>
          </div>
          <button
            type="button"
            tabIndex={0}
            aria-pressed={ruleTriggered}
            onClick={() => setRuleTriggered((was) => !was)}
            className="erp-preview__toggle"
          >
            <SlidersHorizontalIcon className="size-3.5 shrink-0" aria-hidden="true" />
            <span>{scenario.ruleToggleLabel}</span>
          </button>
        </div>

        <div className="erp-preview__status" data-tone={outcome.tone} role="status">
          <div className="flex items-center gap-2 font-semibold text-foreground">
            {outcome.tone === 'coral' ? (
              <ShieldAlertIcon
                className="size-4 shrink-0 text-[var(--tint-coral)]"
                aria-hidden="true"
              />
            ) : outcome.tone === 'amber' ? (
              <ClockIcon className="size-4 shrink-0 text-[var(--tint-amber)]" aria-hidden="true" />
            ) : (
              <CheckCircle2Icon
                className="size-4 shrink-0 text-[var(--tint-emerald)]"
                aria-hidden="true"
              />
            )}
            <span>{outcome.verdict}</span>
          </div>
          <p className="mt-1 text-xs leading-relaxed text-foreground-light">{outcome.summary}</p>
        </div>

        <div className="erp-preview__metrics">
          <div className="erp-preview__metric">
            <span className="text-xs text-foreground-lighter">Stock</span>
            <span className="text-xs font-semibold tabular-nums text-foreground">
              {outcome.stockImpact}
            </span>
          </div>
          <div className="erp-preview__metric">
            <span className="text-xs text-foreground-lighter">Ledger</span>
            <span className="text-xs font-semibold tabular-nums text-foreground">
              {outcome.ledgerImpact}
            </span>
          </div>
        </div>

        <div className="erp-preview__journal" aria-label="Resulting ledger lines">
          {outcome.lines.map((line) => (
            <div key={`${line.account}-${line.side}`} className="erp-preview__journal-row">
              <span className="truncate font-mono text-foreground">{line.account}</span>
              <span
                className={cn(
                  'erp-preview__side',
                  outcome.tone === 'coral' && 'is-coral',
                  outcome.tone === 'amber' && 'is-amber',
                )}
              >
                {line.side}
              </span>
              <span className="font-mono font-semibold tabular-nums text-foreground">
                {line.amount}
              </span>
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}
