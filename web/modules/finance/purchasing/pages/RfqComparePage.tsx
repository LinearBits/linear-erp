import { useEffect, useMemo, useRef, useState } from 'react';
import { useParams } from 'react-router-dom';
import { FileQuestionIcon, TrophyIcon } from 'lucide-react';
import { Chip, chromeText, cn, EmptyState, focusRing, useToast } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { localIsoDay } from '@erp/kit/days';
import { collectPages } from '@erp/kit/collectPages';
import { labelFields, pickRecordLabel, type ErpRecord } from '@erp/kit/entity';
import { countOf, formatMoney } from '@erp/kit/format';
import { str } from '@erp/kit/supplyStock';
import { callErpFunction, fetchEntitiesById, listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { ButtonLink } from '@erp/components/ButtonLink';
import { LoadFailed as LoadNotice } from '@erp/components/CommerceBlocks';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpStack } from '@erp/components/PageKit';
import { RecordAutomationBar } from '@erp/components/RecordAutomationBar';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ConfirmDialog } from '@erp/components/Sheet';
import { LogQuote } from '../components/LogQuote';
import { BackLink, PanelLink } from '../components/parts';
import { QuoteCompareTable } from '../components/QuoteCompareTable';
import { RfqKpis } from '../components/RfqKpis';
import { errorText, mediumDay } from '../lib/format';
import { chipTone, optionOf, RFQ_STATUSES } from '../lib/options';
import { refreshPurchasing } from '../lib/refresh';
import {
  compareQuotes,
  invitedSuppliers,
  rfqLines,
  waitingSuppliers,
  type QuoteColumn,
  type RfqLine,
} from '../lib/quoteCompare';

const OPEN_RFQ = ['draft', 'sent'];

interface Award {
  readonly quote: QuoteColumn;
  readonly supplier: string;
}

/**
 * `/erp/purchasing/rfqs/:id`: an RFQ's quotations side by side (linear-erp
 * `RFQsContent` compare view): unit price and line total per RFQ line, the
 * cheapest offer per line and overall, lead times and validity. Award one
 * (`awardRfq`: the others are marked not chosen and a draft purchase order is
 * raised), or log the quote an invited supplier sent back.
 */
export default function RfqComparePage() {
  const { id = '' } = useParams<{ id: string }>();
  return <RfqCompare key={id} id={id} />;
}

/** One RFQ's comparison, keyed by its id so no banner or typed quote carries over to another. */
function RfqCompare({ id }: { readonly id: string }) {
  const toast = useToast();
  const can = useErpCan();
  const companyCurrency = useErpCurrency();
  const today = localIsoDay();
  const canSeeQuotes = can('vendorquotation:view');
  const canSeeSuppliers = can('vendor:view');
  const [pendingAward, setAward] = useState<Award | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [raised, setRaised] = useState<{ id: string; number: string } | null>(null);
  const raisedRef = useRef<HTMLParagraphElement>(null);

  const rfq = useErpResource(id ? `entity:RFQ:compare:${id}` : null, async (signal) => {
    const page = await listEntities('RFQ', {
      size: 1,
      filter: { id },
      fields: [
        'id',
        'rfq_number',
        'title',
        'description',
        'status',
        'due_date',
        'currency',
        'items',
        'supplier_ids',
        'awarded_quotation_id',
        'awarded_supplier_id',
      ],
      signal,
    });
    return page.items[0] ?? null;
  });
  const quotes = useErpResource(
    id && canSeeQuotes ? `entity:VendorQuotation:compare:${id}` : null,
    (signal) =>
      collectPages(
        (page, size) =>
          listEntities('VendorQuotation', {
            page,
            size,
            sort: '-created_at',
            filter: { rfq_id: id },
            fields: [
              'id',
              'quote_number',
              'supplier_id',
              'supplier_name',
              'total_amount',
              'lead_time_days',
              'valid_until',
              'status',
              'items',
              'currency',
              'notes',
            ],
            signal,
          }),
        { maxPages: Infinity },
      ),
  );
  const r = rfq.data;
  const lines = useMemo(() => rfqLines(r), [r]);
  const invited = useMemo(() => invitedSuppliers(r), [r]);
  const productIds = useMemo(() => [...new Set(lines.map((l) => l.productId))].sort(), [lines]);
  const variantIds = useMemo(
    () => [...new Set(lines.map((l) => l.variantId).filter(Boolean))].sort(),
    [lines],
  );
  const names = useErpResource(
    canSeeQuotes && can('product:view') && productIds.length
      ? `entity:Product:rfq-names:${productIds.join(',')}|${variantIds.join(',')}`
      : null,
    async (signal) => {
      const [products, variants] = await Promise.all([
        fetchEntitiesById('Product', productIds, signal, labelFields('Product')),
        fetchEntitiesById('ProductVariant', variantIds, signal, labelFields('ProductVariant')),
      ]);
      return new Map(
        [...products, ...variants].map((row) => [String(row.id), pickRecordLabel(row)]),
      );
    },
  );
  const vendorIds = useMemo(() => [...invited].sort(), [invited]);
  const vendors = useErpResource(
    canSeeQuotes && canSeeSuppliers && vendorIds.length
      ? `entity:Vendor:labels:${vendorIds.join(',')}`
      : null,
    async (signal) => {
      const rows = await fetchEntitiesById('Vendor', vendorIds, signal, labelFields('Vendor'));
      return new Map(rows.map((row) => [String(row.id), pickRecordLabel(row)]));
    },
  );

  const quoteRows = useMemo(
    () => (canSeeQuotes ? (quotes.data?.items ?? []) : []),
    [canSeeQuotes, quotes.data],
  );
  const comparison = useMemo(
    () => compareQuotes(lines, quoteRows, today),
    [lines, quoteRows, today],
  );
  const currency = str(r?.['currency']) || companyCurrency;
  const open = OPEN_RFQ.includes(str(r?.['status']));
  const canAward = canSeeQuotes && open && can('rfq:edit') && can('purchaseorder:create');
  const award =
    canAward &&
    pendingAward &&
    comparison.columns.some(
      (col) =>
        col.quote === pendingAward.quote.quote &&
        col.expired === pendingAward.quote.expired &&
        col.total === pendingAward.quote.total,
    )
      ? pendingAward
      : null;
  useEffect(() => {
    if (pendingAward && !award && !busy) {
      setAward(null);
      if (canAward) setError('The quote changed. Review the current offer before awarding.');
    }
  }, [award, busy, canAward, pendingAward]);
  const waiting = useMemo(() => waitingSuppliers(invited, quoteRows), [invited, quoteRows]);
  const lineName = (line: RfqLine) =>
    (line.variantId && names.data?.get(line.variantId)) ||
    names.data?.get(line.productId) ||
    line.description ||
    'Product';
  const supplierName = (q: ErpRecord) =>
    str(q['supplier_name']) || vendors.data?.get(str(q['supplier_id'])) || 'Supplier';

  const reloadAll = () => {
    rfq.reload();
    if (canSeeQuotes) quotes.reload();
  };

  const confirmAward = async () => {
    if (!award) return;
    setBusy(true);
    setError(null);
    try {
      const result = await callErpFunction<{ purchase_order_id?: string; order_number?: string }>(
        'awardRfq',
        { rfq_id: id, quotation_id: award.quote.id },
      );
      refreshPurchasing();
      setRaised({ id: str(result?.purchase_order_id), number: str(result?.order_number) });
      toast.push(
        `Awarded to ${award.supplier}${result?.order_number ? `; draft order ${result.order_number} raised` : ''}`,
        'success',
      );
    } catch (err) {
      setError(errorText(err, 'The RFQ was not awarded.'));
      // Someone may have awarded or changed it meanwhile: show where it stands.
      refreshPurchasing();
    } finally {
      setBusy(false);
      setAward(null);
    }
  };

  if (rfq.data === null) {
    return (
      <ErpPage size="large" icon={FileQuestionIcon} eyebrow="Purchasing" title="RFQ not found">
        <EmptyState
          icon={<FileQuestionIcon />}
          title="This request for quotation was not found"
          hint="It may have been deleted, or belong to another company."
          action={<PanelLink to={erpModulePath('purchasing', 'rfqs')}>All RFQs</PanelLink>}
        />
      </ErpPage>
    );
  }

  const backLink = <BackLink to={erpModulePath('purchasing')}>Purchasing</BackLink>;
  if (rfq.error && !r) {
    return (
      <ErpPage
        size="large"
        icon={FileQuestionIcon}
        eyebrow="Purchasing"
        title="Request for quotation"
      >
        <ErpStack>
          {backLink}
          <LoadFailed
            title="Could not load this request for quotation."
            error={rfq.error}
            onRetry={rfq.reload}
          />
        </ErpStack>
      </ErpPage>
    );
  }

  const status = optionOf(RFQ_STATUSES, str(r?.['status'])) ?? RFQ_STATUSES[0];
  const recordPath = `${erpModulePath('purchasing', 'rfqs')}?record=${encodeURIComponent(id)}`;
  const canLog =
    canSeeQuotes &&
    Boolean(r && quotes.data) &&
    open &&
    can('vendorquotation:create') &&
    lines.length > 0;
  const quotesFailed = !quotes.data && Boolean(quotes.error);

  return (
    <ErpPage
      size="large"
      icon={FileQuestionIcon}
      eyebrow="Purchasing · RFQ"
      title={
        r
          ? str(r['title']) || str(r['rfq_number']) || 'Request for quotation'
          : 'Request for quotation'
      }
      description={
        r
          ? [str(r['rfq_number']), r['due_date'] ? `responses due ${mediumDay(r['due_date'])}` : '']
              .filter(Boolean)
              .join(' · ')
          : undefined
      }
      actions={
        <>
          {can('rfq:edit') && (
            <ButtonLink variant="quiet" to={recordPath}>
              Open record
            </ButtonLink>
          )}
          <RefreshButton
            loading={rfq.loading || quotes.loading}
            onClick={reloadAll}
            updatedAt={[rfq.updatedAt, quotes.updatedAt]}
          />
        </>
      }
    >
      <ErpStack>
        {backLink}
        {rfq.error && (
          <LoadNotice quiet what="the latest RFQ" error={rfq.error} onRetry={rfq.reload} />
        )}
        {canSeeQuotes && quotes.error && !quotesFailed && (
          <LoadNotice quiet what="the latest quotes" error={quotes.error} onRetry={quotes.reload} />
        )}
        {error && <ErpFormError>{error}</ErpFormError>}
        {r && (
          <RecordAutomationBar
            entity="RFQ"
            recordId={id}
            recordLabel={str(r['rfq_number'])}
            record={r}
          />
        )}
        {raised && (
          <p
            ref={raisedRef}
            role="status"
            tabIndex={-1}
            className={cn(
              chromeText.sm,
              focusRing,
              'erp-band m-0 flex flex-wrap items-center gap-2 rounded-[var(--radius)] border p-[var(--erp-panel-pad,0.75rem)] text-ink',
            )}
          >
            <TrophyIcon aria-hidden="true" className="size-4 text-good" />
            {`Awarded. Draft purchase order${raised.number ? ` ${raised.number}` : ''} is ready to review and submit.`}
            {raised.id && can('purchaseorder:view') && (
              <PanelLink
                to={`${erpModulePath('purchasing', 'order')}?id=${encodeURIComponent(raised.id)}`}
              >
                Open the order
              </PanelLink>
            )}
          </p>
        )}
        {r && (
          <p className={cn(chromeText.sm, 'm-0 flex flex-wrap items-center gap-2 text-ink2')}>
            <Chip tone={chipTone(status?.tone)} icon={null}>
              {status?.label ?? 'Draft'}
            </Chip>
            <span className="tabular-nums">
              {[
                countOf(lines.length, 'line'),
                `${countOf(invited.length, 'supplier')} asked`,
                canSeeQuotes && (quotes.data ? countOf(quoteRows.length, 'quote') : '—'),
              ]
                .filter(Boolean)
                .join(' · ')}
            </span>
            {str(r['description']) && <span className="text-ink3">{str(r['description'])}</span>}
          </p>
        )}

        {canSeeQuotes ? (
          <>
            <RfqKpis
              state={r && quotes.data ? 'ready' : r && quotesFailed ? 'failed' : 'loading'}
              busy={quotes.loading}
              comparison={comparison}
              quoted={quoteRows.length}
              invited={invited.length}
              waiting={waiting.length}
              currency={currency}
              supplierName={supplierName}
            />

            <QuoteCompareTable
              ready={Boolean(r && quotes.data)}
              error={quotesFailed ? quotes.error : null}
              onRetry={quotes.reload}
              comparison={comparison}
              invitedCount={invited.length}
              currency={currency}
              lineName={lineName}
              supplierName={supplierName}
              canAward={canAward}
              busy={busy}
              onAward={(col) => setAward({ quote: col, supplier: supplierName(col.quote) })}
              canLogQuote={canLog && waiting.length > 0}
              recordPath={can('rfq:edit') ? recordPath : undefined}
            />
          </>
        ) : (
          <EmptyState
            icon={<FileQuestionIcon />}
            title="Quote access required"
            hint="Your role can open this request. Ask a workspace administrator for access to supplier quotations to compare offers."
          />
        )}

        {canLog && (
          <LogQuote
            rfqId={id}
            lines={lines}
            suppliers={waiting}
            supplierLabel={(sid) => vendors.data?.get(sid) ?? 'Supplier'}
            lineLabel={lineName}
            currency={currency}
          />
        )}
      </ErpStack>
      <ConfirmDialog
        open={award !== null}
        title={award ? `Award to ${award.supplier}?` : 'Award'}
        body={
          award
            ? `The RFQ goes to this quote (${formatMoney(award.quote.total, currency)}); the other quotes are marked not chosen, and a draft purchase order is raised with the RFQ quantities at these prices.${award.quote.expired ? ' This quote has expired: check its prices still hold.' : ''}`
            : ''
        }
        confirmLabel="Award and raise order"
        tone="primary"
        busy={busy}
        restoreFocusTo={raisedRef}
        onConfirm={() => void confirmAward()}
        onClose={() => setAward(null)}
      />
    </ErpPage>
  );
}
