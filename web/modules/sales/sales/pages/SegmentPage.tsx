import { useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import {
  MailIcon,
  PencilIcon,
  RefreshCcwIcon,
  ShapesIcon,
  ShoppingBagIcon,
  TriangleAlertIcon,
  UsersIcon,
  WalletIcon,
} from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, Skeleton, useToast } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { countOf, formatCount, formatDecimal, formatMoney } from '@erp/kit/format';
import { createRetryKey } from '@erp/kit/retryKey';
import { createEntity, getEntity } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { ButtonLink } from '@erp/components/ButtonLink';
import { StatTile } from '@erp/components/charts/StatParts';
import { KpiStrip } from '@erp/components/CommerceBlocks';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpStack } from '@erp/components/PageKit';
import { RecordAutomationBar } from '@erp/components/RecordAutomationBar';
import { Timestamp } from '@erp/components/Timestamp';
import { num, text } from '../lib/documents';
import { errorText } from '../lib/format';
import { refreshSegment, storedRules } from '../lib/segmentRules';
import { isActiveSegment, recordPath } from '../components/AudienceParts';
import { SegmentMembers } from '../components/SegmentMembers';
import { SegmentRulesEditor } from '../components/SegmentRulesEditor';

/** `/erp/sales/segment?id=…`: who belongs in a segment, and who is in it. */
export default function SegmentPage() {
  const [idParam] = useQueryParam('id', '');
  const id = idParam.trim();
  return <SegmentScreen key={id} id={id} />;
}

function SegmentScreen({ id }: { readonly id: string }) {
  const toast = useToast();
  const can = useErpCan();
  const currency = useErpCurrency();
  const navigate = useNavigate();
  const [busy, setBusy] = useState(false);
  const [writing, setWriting] = useState(false);
  const refreshingRef = useRef(false);
  const writingRef = useRef(false);
  const writeRetryRef = useRef(createRetryKey());
  const segment = useErpResource(id ? `entity:CustomerSegment:record:${id}` : null, (signal) =>
    getEntity('CustomerSegment', id, signal),
  );
  const row = segment.data;
  const mayEdit = can('customer_segments:edit');
  const all = <ButtonLink to={erpModulePath('sales', 'audiences')}>All segments</ButtonLink>;

  if (!row) {
    return (
      <ErpPage size="default" icon={ShapesIcon} eyebrow="Sales" title="Customer segment">
        {!id || segment.errorStatus === 404 ? (
          <EmptyState
            icon={<ShapesIcon />}
            title={id ? 'This segment was not found' : 'No segment chosen'}
            hint="Open one from the list of segments."
            action={all}
          />
        ) : segment.error ? (
          <LoadFailed
            title="Could not load this segment."
            error={segment.error}
            onRetry={segment.reload}
          />
        ) : (
          <Skeleton ariaLabel="Loading the segment" className="h-64" />
        )}
      </ErpPage>
    );
  }
  const ruled = storedRules(row).length > 0;
  const problem = text(row['refresh_problem']);
  const refresh = async () => {
    if (refreshingRef.current) return;
    refreshingRef.current = true;
    setBusy(true);
    try {
      const figures = await refreshSegment(id);
      toast.push(`${countOf(figures.customers, 'customer')} in the segment`, 'success');
    } catch (err) {
      toast.push(errorText(err, 'It could not be worked out.'), 'error');
    } finally {
      refreshingRef.current = false;
      setBusy(false);
    }
  };
  const write = async () => {
    if (writingRef.current) return;
    writingRef.current = true;
    setWriting(true);
    const payload = {
      name: `To ${text(row['name']) || 'a segment'}`,
      segment_id: id,
    };
    try {
      const made = await createEntity(
        'CustomerCampaign',
        payload,
        writeRetryRef.current.keyFor(JSON.stringify(payload)),
      );
      writeRetryRef.current.settle();
      invalidateErpResources('entity:CustomerCampaign');
      void navigate(
        `${erpModulePath('customers', 'campaigns')}?record=${encodeURIComponent(String(made.id))}`,
      );
    } catch (err) {
      writeRetryRef.current.settle(err);
      toast.push(errorText(err, 'The campaign could not be started.'), 'error');
      writingRef.current = false;
      setWriting(false);
    }
  };
  return (
    <ErpPage
      size="default"
      icon={ShapesIcon}
      eyebrow={isActiveSegment(row) ? 'Segment' : 'Inactive segment'}
      title={text(row['name']) || 'Segment'}
      description={text(row['description']) || undefined}
      actions={
        <>
          <ButtonLink
            variant="quiet"
            to={recordPath('customer-segments', row)}
            icon={<PencilIcon className="size-3.5" />}
          >
            {mayEdit ? 'Name and status' : 'Details'}
          </ButtonLink>
          {ruled && can('customercampaign:create') && (
            <Btn
              loading={writing}
              icon={<MailIcon className="size-3.5" />}
              onClick={() => void write()}
            >
              Write to them
            </Btn>
          )}
          {mayEdit && ruled && (
            <Btn
              loading={busy}
              icon={<RefreshCcwIcon className="size-3.5" />}
              onClick={() => void refresh()}
            >
              Work out now
            </Btn>
          )}
        </>
      }
    >
      <ErpStack>
        <RecordAutomationBar
          entity="CustomerSegment"
          recordId={id}
          recordLabel={text(row['name'])}
          record={row}
        />
        {problem && (
          <p
            role="status"
            className={cn(
              chromeText.sm,
              'm-0 flex items-start gap-2 rounded-[var(--radius)] border border-edge bg-panel2 px-3 py-2 text-warn',
            )}
          >
            <TriangleAlertIcon aria-hidden="true" className="mt-0.5 size-4 shrink-0" />
            <span>{`${problem} The members are the ones from the last time it worked.`}</span>
          </p>
        )}
        <KpiStrip label="The segment in figures" busy={segment.loading}>
          <StatTile
            label="Customers"
            value={formatCount(num(row['customer_count']))}
            hint={
              row['refreshed_at'] ? (
                <>
                  Worked out <Timestamp value={row['refreshed_at']} />
                </>
              ) : (
                'Not worked out yet'
              )
            }
            icon={UsersIcon}
          />
          <StatTile
            label="Spent on average"
            value={formatMoney(num(row['avg_ltv']), currency)}
            hint="All they ever bought, less returns"
            icon={WalletIcon}
          />
          <StatTile
            label="Purchases on average"
            value={formatDecimal(num(row['avg_order_frequency']), 1)}
            icon={ShoppingBagIcon}
          />
        </KpiStrip>
        <SegmentRulesEditor
          key={`${text(row['rules_match'])}:${JSON.stringify(row['rules'])}`}
          segment={row}
          mayEdit={mayEdit}
        />
        {ruled && can('customers:view') && <SegmentMembers segmentId={id} />}
      </ErpStack>
    </ErpPage>
  );
}
