import type { ReactNode } from 'react';
import { CheckCircle2Icon, ClipboardListIcon } from 'lucide-react';
import { ErpSection } from '@erp/components/PageKit';
import { dayMediumLabel } from '@erp/kit/days';
import { formatCount, formatMoney } from '@erp/kit/format';
import type { DraftLinesState } from './useDraftLines';

export function DraftReview({
  draft,
  currency,
  terms,
  due,
  suppliers,
  ready,
  children,
}: {
  readonly draft: DraftLinesState;
  readonly currency?: string;
  readonly terms?: string | undefined;
  readonly due: string;
  readonly suppliers: number;
  readonly ready: boolean;
  readonly children: ReactNode;
}) {
  const purchase = draft.kind === 'purchase';
  const subtotal = draft.lines.reduce(
    (sum, line) => sum + Number(line.price) * Number(line.quantity),
    0,
  );
  const showSubtotal = ready && currency && Number.isFinite(subtotal);
  return (
    <aside className="erp-draft-review" aria-label="Draft review">
      <ErpSection padded title="Draft review" icon={ready ? CheckCircle2Icon : ClipboardListIcon}>
        <dl className="erp-draft-summary" aria-live="polite">
          <div>
            <dt>Lines ready</dt>
            <dd>
              {draft.ready} of {draft.lines.length}
            </dd>
          </div>
          <div>
            <dt>{purchase ? 'Supplier' : 'Suppliers'}</dt>
            <dd>
              {purchase ? (suppliers ? 'Selected' : 'Choose a supplier') : formatCount(suppliers)}
            </dd>
          </div>
          <div>
            <dt>{purchase ? 'Delivery' : 'Responses due'}</dt>
            <dd>{due ? dayMediumLabel(due) : 'Not set'}</dd>
          </div>
          {terms && (
            <div>
              <dt>Terms</dt>
              <dd>{terms}</dd>
            </div>
          )}
          {purchase && (
            <div className="erp-draft-subtotal">
              <dt>Items subtotal</dt>
              <dd translate="no">
                {showSubtotal && currency ? formatMoney(subtotal, currency) : '—'}
              </dd>
            </div>
          )}
        </dl>
        {children}
      </ErpSection>
    </aside>
  );
}
