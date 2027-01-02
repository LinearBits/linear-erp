import { useMemo, useState } from 'react';
import { useParams } from 'react-router-dom';
import { ActivityIcon, SendIcon, WebhookIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn, INPUT_CLS, LiveButton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { formatCount, formatPercent, showingOf } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { useErpCan } from '@erp/hooks/useErpSession';
import { ButtonLink } from '@erp/components/ButtonLink';
import { LoadFailed as CompactLoadFailed, KpiStripSkeleton } from '@erp/components/CommerceBlocks';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed, noMatchesEmpty, SearchField } from '@erp/components/HubParts';
import { bucketLogVolume, LogsBarChart } from '@erp/components/LogsBarChart';
import { ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { useListCursor } from '@erp/components/pageKeys';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import { Sheet } from '@erp/components/Sheet';
import { StatusCode } from '@erp/components/StatusCode';
import { ToneDot } from '@erp/components/ToneDot';
import { StatTile } from '@erp/components/charts/StatParts';
import { webhookEventLabel } from '../lib/webhookEvents';
import {
  DELIVERY_OUTCOMES,
  deliveryOutcome,
  formatDuration,
  readDeliveries,
  statusText,
  successRate,
  type DeliveryOutcome,
  type DeliveryRow,
} from '../lib/webhookLogs';
import { formatDateTime, hostOf } from '../lib/format';
import { usePageParam } from '../lib/urlParams';
import { ListPager } from '../components/ListPager';
import { DeliveryDetail } from './DeliveryDetail';
import { SendTestSheet } from './SendTestSheet';

const PAGE_SIZE = 50;
const OUTCOMES = DELIVERY_OUTCOMES.map((o) => o.value);
const SORTS = ['-created_at', 'created_at', 'event', '-event', 'status', '-status'] as const;
type Sort = (typeof SORTS)[number];

interface WebhookRecord {
  readonly id: string;
  readonly url: string;
  readonly events?: readonly string[] | null;
  readonly status?: string;
}

interface OutcomeCounts {
  readonly all: number;
  readonly delivered: number;
  readonly failed: number;
  readonly dead: number;
  readonly tests: number;
}

const COUNT_OF: Record<DeliveryOutcome, keyof OutcomeCounts> = {
  '': 'all',
  delivered: 'delivered',
  failed: 'failed',
  dead_letter: 'dead',
  test: 'tests',
};

/** How many deliveries end in `outcome` (a one-row read). */
function countOutcome(webhookId: string, outcome: DeliveryOutcome, signal: AbortSignal) {
  return callErpFunction(
    'getWebhookLogs',
    { webhook_id: webhookId, outcome, summary: true, page: 1, size: 1 },
    signal,
  ).then((payload) => readDeliveries(payload).total);
}

/**
 * `/erp/access/webhooks/:webhookId`: one webhook's delivery log
 * (`getWebhookLogs`): every attempt, its answer and timing, filtered by
 * outcome and searchable by event or status code. A delivery that gave up
 * can be sent again (`retryDeadLetter`). "Send test event" posts a sample
 * (`sendTestWebhook`); tests are listed as their own outcome and left out of
 * the delivery counts.
 */
export default function WebhookDeliveriesPage() {
  const { webhookId = '' } = useParams<{ webhookId: string }>();
  const can = useErpCan();
  const [sort, setSort] = useQueryParam<Sort>('sort', '-created_at', { allowed: SORTS });
  const [outcome, setOutcome] = useQueryParam<DeliveryOutcome>('outcome', '', {
    allowed: OUTCOMES,
  });
  const [draft, setDraft, applied] = useQueryText('q', { resets: ['page'] });
  const q = applied.trim();
  const [page, setPage] = usePageParam();
  const [delivery, setDelivery] = useQueryParam('delivery', '');
  const openId = delivery || null;
  const [testing, setTesting] = useState(false);
  const [live, setLive] = useState(false);
  const key = `access:webhook-deliveries:${webhookId}`;

  const hook = useErpResource(webhookId ? `access:webhook:${webhookId}` : null, async (signal) => {
    const list = await callErpFunction<{ readonly items?: readonly WebhookRecord[] | null } | null>(
      'listWebhooks',
      { webhook_id: webhookId, page: 1, size: 1 },
      signal,
    );
    return list?.items?.find((h) => h.id === webhookId) ?? null;
  });
  const log = useErpResource(
    webhookId
      ? `${key}:list:${outcome}:${q}:${page}${sort === '-created_at' ? '' : `:${sort}`}`
      : null,
    async (signal) =>
      readDeliveries(
        await callErpFunction(
          'getWebhookLogs',
          { webhook_id: webhookId, outcome, query: q, sort, summary: true, page, size: PAGE_SIZE },
          signal,
        ),
      ),
  );
  const counts = useErpResource(
    webhookId ? `${key}:counts` : null,
    async (signal): Promise<OutcomeCounts> => {
      const [all, delivered, failed, dead, tests] = await Promise.all([
        countOutcome(webhookId, '', signal),
        countOutcome(webhookId, 'delivered', signal),
        countOutcome(webhookId, 'failed', signal),
        countOutcome(webhookId, 'dead_letter', signal),
        countOutcome(webhookId, 'test', signal),
      ]);
      return { all, delivered, failed, dead, tests };
    },
  );

  const rows = useMemo(
    () => (log.data?.rows ?? []).filter((row) => !row.webhookId || row.webhookId === webhookId),
    [log.data, webhookId],
  );
  const total = log.data?.total ?? 0;
  const open = rows.find((r) => r.id === openId) ?? null;
  const active = can('settings:configure') && !hook.error && hook.data?.status === 'active';
  const refresh = () => {
    hook.reload();
    log.reload();
    counts.reload();
  };
  const c = counts.data;
  const tests = c?.tests ?? 0;
  const sent = c ? Math.max(0, c.all - tests) : 0;
  const rate = c ? successRate(c.delivered, sent) : null;
  const avg = useMemo(() => {
    const timed = rows.filter((r) => r.durationMs > 0);
    return timed.length ? timed.reduce((sum, r) => sum + r.durationMs, 0) / timed.length : 0;
  }, [rows]);
  const volumeBuckets = useMemo(
    () =>
      bucketLogVolume(
        rows,
        (r) => r.createdAt,
        (r) => !r.success,
      ),
    [rows],
  );
  const openDelivery = (row: DeliveryRow) => setDelivery(row.id);
  const cursor = useListCursor(rows, (row) => row.id, { onOpen: openDelivery });
  const showEvery = () => {
    setDraft('');
    setOutcome(null, { resets: ['page'] });
  };

  const columns: DataTableColumn<DeliveryRow>[] = [
    {
      key: 'when',
      header: 'Sent',
      render: (row) => (
        <span className="whitespace-nowrap">
          {formatDateTime(row.createdAt, { seconds: true })}
        </span>
      ),
    },
    {
      key: 'event',
      header: 'Event',
      render: (row) => (
        <span className="inline-flex items-center gap-1.5">
          {webhookEventLabel(row.event)}
          {row.isTest && (
            <Chip tone="muted" icon={null}>
              Test
            </Chip>
          )}
        </span>
      ),
    },
    {
      key: 'outcome',
      header: 'Outcome',
      render: (row) => {
        const o = deliveryOutcome(row);
        return (
          <span className="inline-flex items-center gap-1.5">
            <ToneDot tone={o.tone} />
            {o.label}
          </span>
        );
      },
    },
    {
      key: 'status',
      header: 'Answer',
      render: (row) => <StatusCode code={row.statusCode} fallbackText={statusText(row)} />,
    },
    {
      key: 'took',
      header: 'Took',
      align: 'right',
      render: (row) => formatDuration(row.durationMs),
    },
    {
      key: 'attempt',
      header: 'Attempt',
      align: 'right',
      render: (row) => formatCount(row.attempt || 1),
    },
  ];

  if (hook.data === null) {
    return (
      <ErpPage
        size="large"
        icon={WebhookIcon}
        eyebrow="People and access"
        title="Webhook deliveries"
      >
        <LoadFailed
          title="This webhook is not in this workspace"
          hint="It may have been deleted."
          onRetry={hook.reload}
        />
      </ErpPage>
    );
  }

  return (
    <ErpPage
      size="large"
      icon={ActivityIcon}
      eyebrow="People and access"
      title={hook.data ? `Deliveries to ${hostOf(hook.data.url)}` : 'Webhook deliveries'}
      description={hook.data?.url}
      actions={
        <>
          <ButtonLink
            to={erpModulePath('access', 'webhooks')}
            variant="quiet"
            icon={<WebhookIcon className="size-3.5" />}
          >
            All webhooks
          </ButtonLink>
          {hook.data && can('settings:configure') && (
            <Btn
              disabled={!active}
              icon={<SendIcon className="size-3.5" />}
              onClick={() => setTesting(true)}
            >
              Send test event
            </Btn>
          )}
          <LiveButton
            live={live}
            label={live ? 'Live (10s)' : 'Live'}
            intervalMs={10_000}
            refreshOnStart={false}
            onToggle={setLive}
            onRefresh={refresh}
          />
          <RefreshButton
            loading={log.loading || hook.loading || counts.loading}
            onClick={refresh}
            updatedAt={[log.updatedAt, counts.updatedAt, hook.updatedAt]}
          />
        </>
      }
    >
      <ErpStack>
        {c ? (
          <>
            <KpiRow label="Deliveries at a glance" className="xl:grid-cols-4" busy={counts.loading}>
              <StatTile
                label="Deliveries"
                value={formatCount(sent)}
                icon={SendIcon}
                {...(tests > 0
                  ? { hint: `Plus ${formatCount(tests)} ${tests === 1 ? 'test' : 'tests'}` }
                  : {})}
              />
              <StatTile
                label="Went through"
                value={rate === null ? '—' : formatPercent(rate, 0)}
                hint={`${formatCount(c.delivered)} delivered`}
                tone={rate === null ? 'neutral' : rate >= 95 ? 'good' : rate >= 80 ? 'warn' : 'bad'}
              />
              <StatTile
                label="Gave up"
                value={formatCount(c.dead)}
                hint="Can be sent again"
                tone={c.dead > 0 ? 'bad' : 'neutral'}
                to={`${erpModulePath('access', `webhooks/${encodeURIComponent(webhookId)}`)}?outcome=dead_letter`}
              />
              <StatTile label="Typical time" value={formatDuration(avg)} hint="Across this page" />
            </KpiRow>
            {counts.error && (
              <CompactLoadFailed
                quiet
                what="the latest delivery counts"
                error={counts.error}
                onRetry={counts.reload}
              />
            )}
          </>
        ) : counts.error ? (
          <CompactLoadFailed
            quiet={Boolean(log.error)}
            what="the delivery counts"
            error={counts.error}
            onRetry={counts.reload}
          />
        ) : (
          <KpiStripSkeleton count={4} />
        )}
        {volumeBuckets.length > 0 && (
          <LogsBarChart data={volumeBuckets} title="Delivery volume (this page)" />
        )}
        {hook.error && !hook.data && (
          <CompactLoadFailed
            quiet={Boolean(log.error) || (Boolean(counts.error) && !c)}
            what="this webhook’s address and events"
            error={hook.error}
            onRetry={hook.reload}
          />
        )}
        {hook.data && ((hook.data.events?.length ?? 0) > 0 || hook.data.status !== 'active') && (
          <p className={cn(chromeText.xs, 'flex flex-wrap items-center gap-1 text-ink3')}>
            Sends
            {(hook.data.events ?? []).map((event) => (
              <Chip key={event} icon={null}>
                {webhookEventLabel(event)}
              </Chip>
            ))}
            {hook.data.status !== 'active' && (
              <Chip tone="warn" icon={null}>
                Paused
              </Chip>
            )}
          </p>
        )}
        <ErpStack tight>
          <ErpToolbar
            label="Filter deliveries"
            sticky
            start={
              <>
                <Segments
                  label="Outcome"
                  value={outcome}
                  onChange={(value) => setOutcome(value, { push: true, resets: ['page'] })}
                  options={DELIVERY_OUTCOMES.map((o) => ({
                    value: o.value,
                    label: o.label,
                    count: c?.[COUNT_OF[o.value]],
                    ...('tone' in o ? { tone: o.tone } : {}),
                  }))}
                />
                <SearchField
                  value={draft}
                  onChange={setDraft}
                  label="Search by event, status code or error"
                  placeholder="Event, status code or error"
                  className="max-w-xs min-w-[12rem] flex-1"
                  slashFocus
                />
                <select
                  className={INPUT_CLS}
                  aria-label="Sort deliveries"
                  value={sort}
                  onChange={(event) =>
                    setSort(event.target.value as Sort, { resets: ['page'], push: true })
                  }
                >
                  <option value="-created_at">Newest first</option>
                  <option value="created_at">Oldest first</option>
                  <option value="event">Event A–Z</option>
                  <option value="-event">Event Z–A</option>
                  <option value="status">Delivered first</option>
                  <option value="-status">Gave up first</option>
                </select>
              </>
            }
            end={
              log.data && (
                <span className={cn(chromeText.xs, 'erp-num text-ink3')} aria-live="polite">
                  {showingOf(rows.length, total, 'delivery', 'deliveries')}
                </span>
              )
            }
          />
          {log.error && (
            <LoadFailed title="Deliveries could not load" error={log.error} onRetry={log.reload} />
          )}
          {(log.data || !log.error) && (
            <div className="erp-stacked-records">
              <DataTable
                label="Deliveries"
                columns={columns}
                rows={rows}
                rowKey={(row) => row.id}
                loading={log.loading}
                failed={Boolean(log.error)}
                onRowActivate={openDelivery}
                activeKey={cursor.activeKey ?? openId}
                empty={
                  q || outcome
                    ? noMatchesEmpty({
                        query: q,
                        onClear: showEvery,
                        clearLabel: 'Show every delivery',
                        title: 'No delivery matches',
                        hint: 'Clear the search or show every outcome.',
                      })
                    : {
                        icon: <SendIcon />,
                        title: 'Nothing sent yet',
                        hint: 'Deliveries appear here once one of its events happens in the shop, or when you send a test event.',
                      }
                }
              />
            </div>
          )}
          <ListPager
            page={page}
            total={total}
            size={PAGE_SIZE}
            label="Delivery pages"
            onPageChange={setPage}
          />
        </ErpStack>
      </ErpStack>
      <Sheet
        size="lg"
        open={openId !== null}
        onClose={() => setDelivery(null)}
        title={open ? webhookEventLabel(open.event) : 'Delivery details'}
        subtitle="Delivery"
      >
        {openId && (
          <DeliveryDetail
            key={`${webhookId}:${openId}`}
            webhookId={webhookId}
            deliveryId={openId}
            row={open ?? undefined}
            retryUrl={active ? hook.data?.url : undefined}
            onRetried={refresh}
          />
        )}
      </Sheet>
      <SendTestSheet
        hook={testing && active && hook.data ? hook.data : null}
        onClose={() => setTesting(false)}
        onOpenLog={() => setTesting(false)}
      />
    </ErpPage>
  );
}
