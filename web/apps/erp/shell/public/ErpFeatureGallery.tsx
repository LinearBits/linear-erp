import { Link } from 'react-router-dom';
import {
  ArrowRightIcon,
  CheckIcon,
  GitCompareArrowsIcon,
  LayersIcon,
  WorkflowIcon,
} from 'lucide-react';
import { LandingSectionHeader } from '@/shell/landing/LandingPrimitives';
import dynamicChangesArt from './art/erp-dynamic-changes.webp';
import unifiedOpsArt from './art/erp-unified-operations.webp';
import workflowCanvasArt from './art/erp-workflow-orchestration.webp';

const DYNAMIC_CHANGE_POINTS = [
  'Publish decision tables and trees on any record write or business action hook.',
  'Read every draft diff in plain English and dry-run against real records before activating.',
  'Turn on two-person approval so sensitive pricing, margin, or spending rules never go live solo.',
] as const;

export function ErpFeatureGallery() {
  return (
    <section className="lb-band" aria-labelledby="erp-visual-showcase-title">
      <div className="lb-landing__container space-y-10">
        <LandingSectionHeader
          titleId="erp-visual-showcase-title"
          eyebrow="Built for living operations"
          title="Dynamic changes, visual workflows, and one ledger underneath"
          subtitle="Businesses outgrow hardcoded ERPs. Linear ERP separates policy from code so operations, finance, and store leads evolve workflows safely as conditions change."
        />

        {/* Featured Large Spread: Dynamic Business Rule Changes & Two-Person Approval */}
        <article className="erp-feature-spread">
          <div className="erp-plate">
            <div className="erp-plate__media">
              <img
                src={dynamicChangesArt}
                alt="Side-by-side ERP business rule matrices with illuminated dynamic change sliders, a two-person brass approval lock, curved rollback arc, and uninterrupted operational modules"
                width={1440}
                height={810}
                loading="lazy"
                decoding="async"
                className="erp-plate__img"
              />
            </div>
            <div className="erp-plate__bar">
              <span className="inline-flex items-center gap-2 text-xs font-semibold text-foreground">
                <GitCompareArrowsIcon
                  className="size-3.5 text-[var(--tint-amber)]"
                  aria-hidden="true"
                />
                <span>Live rule diff · Two-person approval · Instant rollback</span>
              </span>
              <span className="lb-tint-pill lb-tint-pill--emerald">Zero downtime</span>
            </div>
          </div>

          <div className="space-y-4">
            <p className="lb-tint-pill lb-tint-pill--amber">Dynamic rule changes</p>
            <h3 className="text-2xl font-bold tracking-tight text-foreground text-balance">
              Update policies in minutes with a full approval trail
            </h3>
            <p className="text-sm leading-relaxed text-foreground-light text-pretty">
              Whether you are raising a purchase approval tier, adjusting seasonal cash-register
              discounts, or adding custom fields to invoices, every edit is versioned, reviewable,
              and reversible in one click.
            </p>
            <ul className="space-y-2.5 text-sm text-foreground-light">
              {DYNAMIC_CHANGE_POINTS.map((point) => (
                <li key={point} className="flex items-start gap-2.5">
                  <span className="mt-0.5 grid size-5 shrink-0 place-items-center rounded-full border border-border-brand bg-surface-75 text-accent">
                    <CheckIcon className="size-3" aria-hidden="true" />
                  </span>
                  <span>{point}</span>
                </li>
              ))}
            </ul>
            <div className="pt-1">
              <Link
                to="/erp/product/workflow"
                className="inline-flex items-center gap-1.5 text-sm font-semibold text-accent hover:underline"
              >
                <span>See Business Rules &amp; Approval Chains</span>
                <ArrowRightIcon className="size-4" aria-hidden="true" />
              </Link>
            </div>
          </div>
        </article>

        {/* Paired Large Plates: Workflow Orchestration + Unified Multi-Location Operations */}
        <div className="erp-feature-pair">
          <article className="erp-feature-card">
            <div className="erp-plate__media">
              <img
                src={workflowCanvasArt}
                alt="Visual ERP workflow orchestration canvas linking a retail checkout trigger through a conditional diamond to warehouse stock, purchase orders, ledger scales, webhooks, and a green execution timeline"
                width={1440}
                height={810}
                loading="lazy"
                decoding="async"
                className="erp-plate__img"
              />
            </div>
            <div className="flex flex-1 flex-col justify-between gap-4 p-5 sm:p-6">
              <div className="space-y-2">
                <p className="inline-flex items-center gap-1.5 text-xs font-semibold text-[var(--tint-amber)]">
                  <WorkflowIcon className="size-3.5" aria-hidden="true" />
                  <span>Visual Workflow Canvas</span>
                </p>
                <h3 className="text-lg font-bold tracking-tight text-foreground">
                  Automate cross-module handoffs with step-level run waterfalls
                </h3>
                <p className="text-sm leading-relaxed text-foreground-light">
                  React when stock drops below reorder level, an invoice passes due, or a supplier
                  delivery arrives short. Inspect every step input, branch decision, webhook retry,
                  and custom edge function from one execution timeline.
                </p>
              </div>
              <div className="flex flex-wrap items-center gap-4 border-t border-border-muted pt-3.5 text-xs font-semibold">
                <Link
                  to="/erp/product/workflow"
                  className="inline-flex items-center gap-1 text-accent hover:underline"
                >
                  <span>Workflows</span>
                  <ArrowRightIcon className="size-3.5" aria-hidden="true" />
                </Link>
                <Link
                  to="/erp/product/integrations"
                  className="inline-flex items-center gap-1 text-foreground-light hover:text-foreground"
                >
                  <span>Integrations &amp; Webhooks</span>
                  <ArrowRightIcon className="size-3.5" aria-hidden="true" />
                </Link>
              </div>
            </div>
          </article>

          <article className="erp-feature-card">
            <div className="erp-plate__media">
              <img
                src={unifiedOpsArt}
                alt="Unified multi-location ERP operations studio diorama with a central emerald double-entry ledger core linked to an offline-ready POS terminal, twin warehouses with transfer bridge, treasury columns, and payroll roster"
                width={1440}
                height={810}
                loading="lazy"
                decoding="async"
                className="erp-plate__img"
              />
            </div>
            <div className="flex flex-1 flex-col justify-between gap-4 p-5 sm:p-6">
              <div className="space-y-2">
                <p className="inline-flex items-center gap-1.5 text-xs font-semibold text-accent">
                  <LayersIcon className="size-3.5" aria-hidden="true" />
                  <span>One Core · Every Location</span>
                </p>
                <h3 className="text-lg font-bold tracking-tight text-foreground">
                  POS, warehouses, double-entry finance, and payroll in lockstep
                </h3>
                <p className="text-sm leading-relaxed text-foreground-light">
                  Ring up customers even offline at the till, move serialized stock across branches,
                  reconcile banks and cost centers, and run payroll—all governed by row-level tenant
                  isolation and segregated duties.
                </p>
              </div>
              <div className="flex flex-wrap items-center gap-4 border-t border-border-muted pt-3.5 text-xs font-semibold">
                <Link
                  to="/erp/product/pos"
                  className="inline-flex items-center gap-1 text-accent hover:underline"
                >
                  <span>Point of Sale</span>
                  <ArrowRightIcon className="size-3.5" aria-hidden="true" />
                </Link>
                <Link
                  to="/erp/product/inventory"
                  className="inline-flex items-center gap-1 text-foreground-light hover:text-foreground"
                >
                  <span>Inventory</span>
                  <ArrowRightIcon className="size-3.5" aria-hidden="true" />
                </Link>
                <Link
                  to="/erp/product/finance"
                  className="inline-flex items-center gap-1 text-foreground-light hover:text-foreground"
                >
                  <span>Finance</span>
                  <ArrowRightIcon className="size-3.5" aria-hidden="true" />
                </Link>
              </div>
            </div>
          </article>
        </div>
      </div>
    </section>
  );
}

