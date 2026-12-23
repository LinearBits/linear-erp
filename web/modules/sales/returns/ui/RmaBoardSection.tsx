import { useRef, useState, type FormEvent } from 'react';
import { flushSync } from 'react-dom';
import { Link } from 'react-router-dom';
import { ClipboardListIcon } from 'lucide-react';
import { Btn, chromeText, cn, Field, focusRing, TextArea, useToast } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { isoDayOf } from '@erp/kit/days';
import type { ErpEntityAction, ErpRecord } from '@erp/kit/entity';
import { formatCount } from '@erp/kit/format';
import { listEntities } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useActionAvailable } from '@erp/hooks/useErpActionContext';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { ErpBoard } from '@erp/components/ErpBoard';
import { focusFirstInvalid } from '@erp/components/ErpFormError';
import { ErpSection, ErpSwitch } from '@erp/components/PageKit';
import { ConfirmDialog, Sheet } from '@erp/components/Sheet';
import { SeeAll, StatusChip } from '@erp/components/CommerceBlocks';
import { Timestamp } from '@erp/components/Timestamp';
import { priorityOption, RMA_BOARD, rmaEligibilitySummary, rmaMove } from '../lib/returnsHub';
import { RMA_REQUEST_STATUSES } from '../statuses';
import { errorText } from './shared';

const CARDS_PER_COLUMN = 25;
const REQUESTS = erpModulePath('returns', 'rma-requests');

export interface RmaBoardData {
  readonly items: readonly ErpRecord[];
  /** Requests per board status, beyond the cards loaded. */
  readonly totals: Readonly<Record<string, number>>;
}

export async function loadRmaBoard(signal: AbortSignal): Promise<RmaBoardData> {
  const columns = await Promise.all(
    RMA_BOARD.map((status) =>
      listEntities('RmaRequest', {
        filter: { status },
        sort: '-created_at',
        size: CARDS_PER_COLUMN,
        fields: [
          'id',
          'request_number',
          'name',
          'customer_name',
          'customer_id',
          'reason',
          'priority',
          'status',
          'requested_at',
          'raw_payload',
          'created_at',
          'created_by_id',
        ],
        signal,
      }),
    ),
  );
  return {
    items: columns.flatMap((column) => column.items),
    totals: Object.fromEntries(RMA_BOARD.map((status, i) => [status, columns[i]?.total ?? 0])),
  };
}

interface PendingMove {
  readonly record: ErpRecord;
  readonly action: ErpEntityAction;
}

/** The day a request was made: its requested day as written, else the day it was recorded. */
function RequestDay({ row }: { readonly row: ErpRecord }) {
  const requested = row['requested_at'];
  return isoDayOf(requested) ? (
    <Timestamp value={requested} show="day" />
  ) : (
    <Timestamp value={row['created_at']} show="date" />
  );
}

function RmaCard({ row, details }: { readonly row: ErpRecord; readonly details: boolean }) {
  const eligibility = details ? rmaEligibilitySummary(row) : null;
  return (
    <Link
      to={`${REQUESTS}?record=${encodeURIComponent(String(row.id ?? ''))}`}
      className={cn(focusRing, 'flex flex-col gap-1 rounded')}
    >
      <span className="flex items-center gap-1.5">
        <span className={cn(chromeText.sm, 'min-w-0 flex-1 truncate font-medium text-ink')}>
          {String(row['request_number'] ?? '') || String(row['name'] ?? '') || 'Request'}
        </span>
        {String(row['priority'] ?? 'normal') !== 'normal' && (
          <StatusChip option={priorityOption(row['priority'])} />
        )}
      </span>
      <span className={cn(chromeText.xs, 'truncate text-ink2')}>
        {String(row['customer_name'] ?? '') || 'No customer'}
      </span>
      {details && (
        <>
          <span className={cn(chromeText.xs, 'line-clamp-2 text-ink3')}>
            {String(row['reason'] ?? '')}
          </span>
          {eligibility && (
            <span className={cn(chromeText.xs, 'text-ink2')}>
              {eligibility.label}
              {eligibility.reason ? ` — ${eligibility.reason}` : ''}
            </span>
          )}
          <span className={cn(chromeText.xs, 'text-ink3 tabular-nums')}>
            <RequestDay row={row} />
          </span>
        </>
      )}
    </Link>
  );
}

/**
 * RMA requests on a board whose moves are the lifecycle steps (submit,
 * approve, reject); a step that needs a reason or a confirmation asks first.
 * The board itself moves focus with a card once it is read again.
 */
export function RmaBoardSection({
  data,
  loading,
}: {
  readonly data: RmaBoardData | undefined;
  readonly loading: boolean;
}) {
  const can = useErpCan();
  const available = useActionAvailable();
  const [details, setDetails] = useScreenPref<boolean>('rmaCardDetails', true);
  const toast = useToast();
  const [pending, setPending] = useState<PendingMove | null>(null);
  const [reason, setReason] = useState('');
  const [reasonError, setReasonError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const formRef = useRef<HTMLFormElement>(null);
  const totals = data?.totals ?? {};
  const mayEdit = can('rma_requests:edit');

  const run = async ({ record, action }: PendingMove, typed = '') => {
    setBusy(true);
    try {
      await action.run(record, typed ? { reason: typed } : {});
      toast.push(action.done, 'success');
      invalidateErpResources('entity:RmaRequest:');
      setPending(null);
      setReason('');
    } catch (err) {
      toast.push(errorText(err, 'That step did not go through.'), 'error');
    } finally {
      setBusy(false);
    }
  };

  const onMove = (record: ErpRecord, to: string) => {
    const action = rmaMove(record, to);
    if (!action) return;
    if (action.reason || action.confirm) setPending({ record, action });
    else void run({ record, action });
  };

  const submitReason = (event: FormEvent) => {
    event.preventDefault();
    if (!pending || busy) return;
    if (pending.action.reason?.required && !reason.trim()) {
      flushSync(() => setReasonError('Say why, so the customer can be told.'));
      focusFirstInvalid(formRef.current);
      return;
    }
    void run(pending, reason.trim());
  };

  return (
    <>
      <ErpSection
        title="Return authorisations"
        icon={ClipboardListIcon}
        count={data ? RMA_BOARD.reduce((sum, status) => sum + (totals[status] ?? 0), 0) : undefined}
        description="Drag a draft to Submitted, or a submitted request to Approved or Rejected; each card’s menu does the same from the keyboard."
        landmark
        actions={
          <>
            <ErpSwitch label="Card details" checked={details} onChange={setDetails} />
            <SeeAll to={REQUESTS}>All requests</SeeAll>
          </>
        }
        bodyClassName="p-2"
      >
        <ErpBoard<ErpRecord>
          label="RMA requests by status"
          loading={loading}
          columns={RMA_BOARD.map((status) => {
            const option = RMA_REQUEST_STATUSES.find((o) => o.value === status);
            const total = totals[status] ?? 0;
            return {
              id: status,
              title: option?.label ?? status,
              tone: option?.tone,
              meta:
                total > CARDS_PER_COLUMN
                  ? `${formatCount(CARDS_PER_COLUMN)} of ${formatCount(total)}`
                  : undefined,
            };
          })}
          items={data?.items ?? []}
          itemKey={(row) => String(row.id)}
          columnOf={(row) => String(row['status'] ?? '').toLowerCase()}
          canMove={(row, to) => {
            const action = rmaMove(row, to);
            return (
              action !== null &&
              can(action.permission ?? 'rma_requests:edit') &&
              available(action, row)
            );
          }}
          onMove={mayEdit ? onMove : undefined}
          emptyColumn="No requests"
          renderCard={(row) => <RmaCard row={row} details={details} />}
        />
      </ErpSection>

      <ConfirmDialog
        open={pending !== null && !pending.action.reason}
        title={
          pending
            ? `${pending.action.label} ${String(pending.record['request_number'] ?? '') || 'this request'}?`
            : ''
        }
        body={pending?.action.confirm ?? ''}
        confirmLabel={pending?.action.label ?? 'Confirm'}
        tone={pending?.action.danger ? 'danger' : 'primary'}
        busy={busy}
        onConfirm={() => pending && void run(pending)}
        onClose={() => setPending(null)}
      />
      <Sheet
        open={pending !== null && pending.action.reason !== undefined}
        onClose={() => {
          setPending(null);
          setReason('');
          setReasonError(null);
        }}
        title={
          pending
            ? `${pending.action.label} ${String(pending.record['request_number'] ?? 'request')}`
            : ''
        }
        subtitle={pending ? String(pending.record['customer_name'] ?? '') : undefined}
      >
        <form ref={formRef} onSubmit={submitReason} className="flex flex-col gap-3">
          <Field
            label={pending?.action.reason?.label ?? 'Reason'}
            required={pending?.action.reason?.required === true}
            error={reasonError}
          >
            <TextArea
              value={reason}
              rows={3}
              autoFocus
              onChange={(e) => {
                setReason(e.target.value);
                setReasonError(null);
              }}
            />
          </Field>
          <Btn
            type="submit"
            variant={pending?.action.danger ? 'danger' : 'primary'}
            loading={busy}
            className="self-end"
          >
            {pending?.action.label ?? 'Confirm'}
          </Btn>
        </form>
      </Sheet>
    </>
  );
}
