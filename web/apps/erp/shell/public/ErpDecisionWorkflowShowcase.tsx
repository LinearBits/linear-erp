import { useState } from 'react';
import {
  ArrowRightIcon,
  CheckCircle2Icon,
  GitBranchIcon,
  ShieldAlertIcon,
  SlidersHorizontalIcon,
  UserCheckIcon,
} from 'lucide-react';
import { Link } from 'react-router-dom';
import { cn } from '@/lib/utils/cn';
import {
  LandingFeedbackBadge,
  LandingSectionHeader,
  LandingSegmentedTabs,
  type SegmentedTabItem,
} from '@/shell/landing/LandingPrimitives';
import { ErpLiveWorkflowDemo } from './ErpLiveWorkflowDemo';

type HookId = 'purchase_order' | 'pos_discount' | 'stock_adjustment';
type VerdictTone = 'emerald' | 'amber' | 'coral';

interface ScenarioPreset {
  readonly id: string;
  readonly label: string;
  readonly value: number;
  readonly detail: string;
}

interface RuleRowEvaluation {
  readonly id: string;
  readonly condition: string;
  readonly outcome: string;
  readonly tone: VerdictTone;
}

interface DecisionOutcome {
  readonly matchedRowId: string;
  readonly verdictLabel: string;
  readonly tone: VerdictTone;
  readonly fieldChanges: readonly string[];
  readonly plainEnglish: string;
}

interface HookConfig {
  readonly id: HookId;
  readonly tabLabel: string;
  readonly hookKey: string;
  readonly summary: string;
  readonly dynamicChangeLabel: string;
  readonly dynamicChangeNote: string;
  readonly presets: readonly ScenarioPreset[];
  readonly getRows: (tightened: boolean) => readonly RuleRowEvaluation[];
  readonly evaluate: (value: number, tightened: boolean) => DecisionOutcome;
}

const HOOK_TABS: readonly SegmentedTabItem<HookId>[] = [
  { id: 'purchase_order', label: 'Purchase order' },
  { id: 'pos_discount', label: 'POS discount' },
  { id: 'stock_adjustment', label: 'Stock write-off' },
];

const HOOKS: Readonly<Record<HookId, HookConfig>> = {
  purchase_order: {
    id: 'purchase_order',
    tabLabel: 'Purchase order',
    hookKey: 'record.purchase_order.create',
    summary: 'Evaluated inside the write transaction before a purchase order commits.',
    dynamicChangeLabel: 'Director limit ($10k → $5k)',
    dynamicChangeNote: 'Policy tightened live without redeploying',
    presets: [
      { id: 'small', label: '$2,400', value: 2400, detail: 'Routine restock' },
      { id: 'mid', label: '$7,800', value: 7800, detail: 'Quarterly bulk' },
      { id: 'high', label: '$62,000', value: 62000, detail: 'Over budget cap' },
    ],
    getRows: (tightened) => [
      {
        id: 'po-auto',
        condition: `Total < ${tightened ? '$5,000' : '$10,000'}`,
        outcome: 'Auto-approve & fill Net 30',
        tone: 'emerald',
      },
      {
        id: 'po-approve',
        condition: `${tightened ? '$5,000' : '$10,000'} – $50,000`,
        outcome: 'Route to Finance Director',
        tone: 'amber',
      },
      {
        id: 'po-block',
        condition: 'Total > $50,000',
        outcome: 'Refuse (422) & roll back',
        tone: 'coral',
      },
    ],
    evaluate: (value, tightened) => {
      const limit = tightened ? 5000 : 10000;
      if (value > 50000) {
        return {
          matchedRowId: 'po-block',
          verdictLabel: 'Refused (422) · Transaction rolled back',
          tone: 'coral',
          fieldChanges: ['No partial rows written', 'Named rule logged in history'],
          plainEnglish: `Orders above $50,000 cannot be created directly; split by budget period or raise the cap in Business Rules.`,
        };
      }
      if (value >= limit) {
        return {
          matchedRowId: 'po-approve',
          verdictLabel: 'Routed for Finance Director approval',
          tone: 'amber',
          fieldChanges: [
            'status = "pending_approval"',
            'cost_center = "OPS-NORTH"',
            'approver_role = "finance_director"',
          ],
          plainEnglish: `Because $${value.toLocaleString()} meets the $${limit.toLocaleString()} threshold, the rule stamps the cost center and holds dispatch until Finance approves.`,
        };
      }
      return {
        matchedRowId: 'po-auto',
        verdictLabel: 'Auto-approved · Fields populated',
        tone: 'emerald',
        fieldChanges: ['payment_terms = "Net 30"', 'cost_center = "OPS-NORTH"', 'status = "open"'],
        plainEnglish: `Under $${limit.toLocaleString()}, the rule fills supplier terms and cost center inside the same transaction and releases the PO immediately.`,
      };
    },
  },
  pos_discount: {
    id: 'pos_discount',
    tabLabel: 'POS discount',
    hookKey: 'action.pos.apply_discount',
    summary: 'Asked before a till discount applies to a live customer basket.',
    dynamicChangeLabel: 'Cashier cap (15% → 10%)',
    dynamicChangeNote: 'Seasonal margin guardrail active',
    presets: [
      { id: 'd-8', label: '8% off', value: 8, detail: 'Member promo' },
      { id: 'd-14', label: '14% off', value: 14, detail: 'Floor override' },
      { id: 'd-32', label: '32% off', value: 32, detail: 'Below cost' },
    ],
    getRows: (tightened) => [
      {
        id: 'pos-ok',
        condition: `Discount ≤ ${tightened ? '10%' : '15%'}`,
        outcome: 'Apply & tag promo code',
        tone: 'emerald',
      },
      {
        id: 'pos-sup',
        condition: `${tightened ? '11%' : '16%'} – 25%`,
        outcome: 'Require supervisor PIN',
        tone: 'amber',
      },
      {
        id: 'pos-stop',
        condition: 'Discount > 25%',
        outcome: 'Refuse below margin floor',
        tone: 'coral',
      },
    ],
    evaluate: (value, tightened) => {
      const cap = tightened ? 10 : 15;
      if (value > 25) {
        return {
          matchedRowId: 'pos-stop',
          verdictLabel: 'Refused (422) · Margin floor protected',
          tone: 'coral',
          fieldChanges: ['Discount rejected on till', 'Audit entry recorded with cashier ID'],
          plainEnglish: `A ${value}% discount breaches the 25% margin floor; the till refuses the override and names the active margin rule.`,
        };
      }
      if (value > cap) {
        return {
          matchedRowId: 'pos-sup',
          verdictLabel: 'Supervisor PIN required',
          tone: 'amber',
          fieldChanges: ['approval_role = "till_supervisor"', 'reason_code = "override_required"'],
          plainEnglish: `${value}% exceeds the ${cap}% cashier limit, so the register pauses for a branch supervisor PIN before completing checkout.`,
        };
      }
      return {
        matchedRowId: 'pos-ok',
        verdictLabel: 'Applied live on till',
        tone: 'emerald',
        fieldChanges: ['discount_pct = ' + value + '%', 'gl_account = "4050-Discounts"'],
        plainEnglish: `${value}% stays inside the ${cap}% cashier threshold; the discount posts cleanly to the discounts account and updates shift totals.`,
      };
    },
  },
  stock_adjustment: {
    id: 'stock_adjustment',
    tabLabel: 'Stock write-off',
    hookKey: 'record.stock_adjustment.create',
    summary: 'Evaluated when a warehouse cycle count records a shrinkage or damage variance.',
    dynamicChangeLabel: 'Flag variance > $500 (was $1k)',
    dynamicChangeNote: 'Quarter-end audit sensitivity enabled',
    presets: [
      { id: 's-180', label: '$180', value: 180, detail: 'Damaged carton' },
      { id: 's-720', label: '$720', value: 720, detail: 'Cycle count delta' },
      { id: 's-6400', label: '$6,400', value: 6400, detail: 'Closed fiscal period' },
    ],
    getRows: (tightened) => [
      {
        id: 'st-ok',
        condition: `Variance < ${tightened ? '$500' : '$1,000'}`,
        outcome: 'Post shrinkage journal',
        tone: 'emerald',
      },
      {
        id: 'st-rev',
        condition: `${tightened ? '$500' : '$1,000'} – $5,000`,
        outcome: 'Hold for Controller review',
        tone: 'amber',
      },
      {
        id: 'st-lock',
        condition: 'Variance > $5,000',
        outcome: 'Block & open audit hold',
        tone: 'coral',
      },
    ],
    evaluate: (value, tightened) => {
      const cap = tightened ? 500 : 1000;
      if (value > 5000) {
        return {
          matchedRowId: 'st-lock',
          verdictLabel: 'Refused (422) · Audit recount required',
          tone: 'coral',
          fieldChanges: ['Inventory balance untouched', 'Variance alert queued for CFO'],
          plainEnglish: `Write-offs over $5,000 are blocked automatically until a blind recount is verified.`,
        };
      }
      if (value >= cap) {
        return {
          matchedRowId: 'st-rev',
          verdictLabel: 'Held for Controller sign-off',
          tone: 'amber',
          fieldChanges: ['status = "awaiting_controller"', 'ledger_post = "deferred"'],
          plainEnglish: `A $${value.toLocaleString()} variance crosses the $${cap.toLocaleString()} review rule, holding the ledger journal until the Controller signs off.`,
        };
      }
      return {
        matchedRowId: 'st-ok',
        verdictLabel: 'Posted to Inventory & GL',
        tone: 'emerald',
        fieldChanges: ['inventory_qty = adjusted', 'gl_debit = "5190-Shrinkage"'],
        plainEnglish: `Under $${cap.toLocaleString()}, the adjustment updates warehouse stock and posts a balanced shrinkage entry immediately.`,
      };
    },
  },
};

export function ErpDecisionWorkflowShowcase({ signedIn }: { readonly signedIn: boolean }) {
  const [hookId, setHookId] = useState<HookId>('purchase_order');
  const [presetIdx, setPresetIdx] = useState(1);
  const [tightened, setTightened] = useState(false);
  const [secondPersonGate, setSecondPersonGate] = useState(true);

  const hook = HOOKS[hookId];
  const preset = hook.presets[presetIdx] ?? hook.presets[0]!;
  const rows = hook.getRows(tightened);
  const outcome = hook.evaluate(preset.value, tightened);

  const selectHook = (next: HookId) => {
    setHookId(next);
    setPresetIdx(1);
    setTightened(false);
  };

  return (
    <section
      id="decision-workflow"
      className="lb-band lb-band--surface"
      aria-labelledby="erp-decision-lab-title"
    >
      <div className="lb-landing__container space-y-6">
        <LandingSectionHeader
          titleId="erp-decision-lab-title"
          eyebrow="Decision Engine & Dynamic Workflow"
          title="Edit a business rule live and watch transactions react"
          subtitle="Put decision tables and trees in front of every record write or action. Change thresholds, auto-fill fields, route approvals, or block bad writes without touching application code."
          action={
            <Link
              to="/erp/product/workflow"
              className="inline-flex items-center gap-1 text-sm font-semibold text-accent hover:underline"
            >
              <span>Inspect Workflows module</span>
              <ArrowRightIcon className="size-4" aria-hidden="true" />
            </Link>
          }
        />

        <div className="erp-decision-lab">
          {/* Interactive Decision Table + Dynamic Rule Change Simulator */}
          <div className="lb-stage" data-testid="erp-decision-rules-demo">
            <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border-muted bg-surface-75 px-4 py-3">
              <div className="flex items-center gap-2">
                <span className="lb-tint-icon--amber grid size-7 place-items-center rounded-md border">
                  <GitBranchIcon className="size-3.5" aria-hidden="true" />
                </span>
                <div>
                  <p className="text-xs font-semibold text-foreground">
                    Live Decision Rule Evaluator
                  </p>
                  <p className="font-mono text-xs text-foreground-lighter">{hook.hookKey}</p>
                </div>
              </div>
              <LandingSegmentedTabs
                ariaLabel="ERP rule hooks"
                items={HOOK_TABS}
                value={hookId}
                onChange={selectHook}
                panelId="erp-decision-rule-panel"
              />
            </div>

            <div id="erp-decision-rule-panel" role="tabpanel" className="space-y-4 p-4 sm:p-5">
              {/* Step 1: Pick test transaction input */}
              <div className="flex flex-wrap items-center justify-between gap-2">
                <p className="text-xs font-medium text-foreground-light">{hook.summary}</p>
                <div className="flex flex-wrap gap-1.5" role="group" aria-label="Test transaction">
                  {hook.presets.map((item, idx) => (
                    <button
                      key={item.id}
                      tabIndex={0}
                      type="button"
                      aria-pressed={idx === presetIdx}
                      onClick={() => setPresetIdx(idx)}
                      className={cn(
                        'lb-btn lb-btn--sm tabular-nums',
                        idx === presetIdx ? 'lb-btn--primary' : 'lb-btn--ghost',
                      )}
                    >
                      <span>{item.label}</span>
                    </button>
                  ))}
                </div>
              </div>

              {/* Step 2: Live Dynamic Change Controls */}
              <div className="grid gap-2 sm:grid-cols-2">
                <button
                  tabIndex={0}
                  type="button"
                  aria-pressed={tightened}
                  onClick={() => setTightened((curr) => !curr)}
                  className="erp-toggle-btn justify-between"
                >
                  <span className="inline-flex items-center gap-2">
                    <SlidersHorizontalIcon
                      className="size-3.5 shrink-0 text-accent"
                      aria-hidden="true"
                    />
                    <span>{hook.dynamicChangeLabel}</span>
                  </span>
                  <span className="erp-switch-track" aria-hidden="true">
                    <span className="erp-switch-thumb" />
                  </span>
                </button>

                <button
                  tabIndex={0}
                  type="button"
                  aria-pressed={secondPersonGate}
                  onClick={() => setSecondPersonGate((curr) => !curr)}
                  className="erp-toggle-btn justify-between"
                >
                  <span className="inline-flex items-center gap-2">
                    <UserCheckIcon className="size-3.5 shrink-0 text-accent" aria-hidden="true" />
                    <span>Require 2nd-person rule approval</span>
                  </span>
                  <span className="erp-switch-track" aria-hidden="true">
                    <span className="erp-switch-thumb" />
                  </span>
                </button>
              </div>

              {/* Step 3: Live Decision Table Rows */}
              <div className="space-y-1.5" role="list" aria-label="Decision table rows">
                {rows.map((row) => {
                  const matched = row.id === outcome.matchedRowId;
                  return (
                    <div
                      key={row.id}
                      role="listitem"
                      data-matched={matched ? row.tone : undefined}
                      className="erp-rule-row"
                    >
                      <span className="font-mono font-semibold text-foreground">
                        {row.condition}
                      </span>
                      <span className="text-foreground-light">{row.outcome}</span>
                      <span
                        className={cn(
                          'lb-tint-pill',
                          matched && row.tone === 'emerald' && 'lb-tint-pill--emerald',
                          matched && row.tone === 'amber' && 'lb-tint-pill--amber',
                          matched && row.tone === 'coral' && 'lb-tint-pill--coral',
                        )}
                      >
                        {matched ? 'Matched' : 'Standby'}
                      </span>
                    </div>
                  );
                })}
              </div>

              {/* Step 4: Dynamic Field Mutations & Plain-English Rule Readout */}
              <div className="rounded-lg border border-border-default bg-surface-75 p-3.5 space-y-2.5">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <span className="inline-flex items-center gap-1.5 text-xs font-semibold text-foreground">
                    {outcome.tone === 'coral' ? (
                      <ShieldAlertIcon
                        className="size-3.5 text-[var(--tint-coral)]"
                        aria-hidden="true"
                      />
                    ) : (
                      <CheckCircle2Icon className="size-3.5 text-accent" aria-hidden="true" />
                    )}
                    <span>{outcome.verdictLabel}</span>
                  </span>
                  <span className="text-xs text-foreground-lighter">
                    {tightened
                      ? secondPersonGate
                        ? 'Draft queued in Changes to approve'
                        : hook.dynamicChangeNote
                      : 'Standard published rule'}
                  </span>
                </div>

                <div className="flex flex-wrap gap-1.5">
                  {outcome.fieldChanges.map((change) => (
                    <span key={change} className="lb-tint-pill font-mono">
                      {change}
                    </span>
                  ))}
                </div>

                <LandingFeedbackBadge
                  className="w-full"
                  tone={
                    outcome.tone === 'coral'
                      ? 'warn'
                      : outcome.tone === 'amber'
                        ? 'info'
                        : 'success'
                  }
                >
                  {outcome.plainEnglish}
                </LandingFeedbackBadge>
              </div>
            </div>
          </div>

          {/* Synchronized Multi-Module Transaction Preview */}
          <ErpLiveWorkflowDemo signedIn={signedIn} />
        </div>
      </div>
    </section>
  );
}
