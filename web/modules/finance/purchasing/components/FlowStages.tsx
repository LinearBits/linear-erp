import { Link } from 'react-router-dom';
import {
  ArrowRightIcon,
  ClipboardListIcon,
  FileQuestionIcon,
  FileTextIcon,
  PackageCheckIcon,
  ShoppingBasketIcon,
  TruckIcon,
  type LucideIcon,
} from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { formatCount } from '@erp/kit/format';
import { ErpGrid } from '@erp/components/PageKit';

/** Undefined counts are loading. Null stages are outside this viewer's permissions. */
interface FlowCounts {
  readonly requests: number | null | undefined;
  readonly rfqs: number | null | undefined;
  readonly quotes: number | null | undefined;
  readonly inProgress: number | undefined;
  readonly incoming: number | undefined;
  readonly received: number | null | undefined;
}

interface FlowStage {
  readonly id: keyof FlowCounts;
  readonly icon: LucideIcon;
  readonly label: string;
  readonly hint: string;
  readonly to: string;
}

const STAGES: readonly FlowStage[] = [
  {
    id: 'requests',
    icon: ShoppingBasketIcon,
    label: 'Requests waiting',
    hint: 'Asked for, not ordered',
    to: erpModulePath('purchasing', 'requests'),
  },
  {
    id: 'rfqs',
    icon: FileQuestionIcon,
    label: 'Open RFQs',
    hint: 'Draft or sent',
    to: erpModulePath('purchasing', 'rfqs'),
  },
  {
    id: 'quotes',
    icon: FileTextIcon,
    label: 'Quotes to review',
    hint: 'Received, not awarded',
    to: `${erpModulePath('purchasing', 'quotations')}?status=received`,
  },
  {
    id: 'inProgress',
    icon: ClipboardListIcon,
    label: 'Orders in progress',
    hint: 'Draft to approved',
    to: erpModulePath('purchasing', 'orders'),
  },
  {
    id: 'incoming',
    icon: TruckIcon,
    label: 'On the way',
    hint: 'Sent or partly received',
    to: `${erpModulePath('purchasing', 'orders')}?status=sent`,
  },
  {
    id: 'received',
    icon: PackageCheckIcon,
    label: 'Received this month',
    hint: 'Goods receipts',
    to: erpModulePath('inventory', 'receipts'),
  },
];

/** Request → RFQ → quote → order → receipt as linked stages, each with its live count. */
export function FlowStages({ counts }: { readonly counts: FlowCounts }) {
  const stages = STAGES.filter(({ id }) => counts[id] !== null);
  return (
    <nav aria-label="Procurement flow">
      <ErpGrid as="ol" fit min="10.5rem" className="gap-2">
        {stages.map(({ id, icon: Icon, label, hint, to }, index) => {
          const count = counts[id];
          return (
            <li key={id} className="@container min-w-0">
              <Link
                to={to}
                className={cn(
                  focusRing,
                  'erp-card flex min-w-0 flex-1 items-center gap-2.5 border p-[var(--erp-panel-pad,0.75rem)] active:scale-[0.99]',
                )}
              >
                <span aria-hidden="true" className="erp-chip erp-chip--solid size-8">
                  <Icon className="size-4" />
                </span>
                <span className="min-w-0">
                  <span className={cn(chromeText.xs, 'block wrap-anywhere text-ink2')}>
                    {label}
                  </span>
                  <span className="block text-[length:var(--fs-lg,1.125rem)] leading-tight font-semibold tabular-nums text-ink">
                    {count == null ? '—' : formatCount(count)}
                  </span>
                  <span className={cn(chromeText.xs, 'block wrap-anywhere text-ink3')}>{hint}</span>
                </span>
                {index < stages.length - 1 && (
                  <ArrowRightIcon
                    aria-hidden="true"
                    className="ms-auto hidden size-4 shrink-0 text-ink3 @min-[13rem]:block rtl:-scale-x-100"
                  />
                )}
              </Link>
            </li>
          );
        })}
      </ErpGrid>
    </nav>
  );
}
