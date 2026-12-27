import { useId, useRef, useState } from 'react';
import { WebhookIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn, EmptyStatePresentational, useToast } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { formatCount, showingOf } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { ButtonLink } from '@erp/components/ButtonLink';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import { firstControl, useFocusRescue } from '@erp/components/focusRescue';
import { LoadFailed } from '@erp/components/HubParts';
import { NewButton } from '@erp/components/NewButton';
import { ErpStack, ErpSwitch, ErpToolbar } from '@erp/components/PageKit';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ConfirmDialog, Sheet } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { webhookEventLabel } from '../lib/webhookEvents';
import { errorText, hostOf } from '../lib/format';
import { usePageParam } from '../lib/urlParams';
import { ListPager } from '../components/ListPager';
import { When } from '../components/When';
import { DeadLetterQueue } from './DeadLetterQueue';
import { NewWebhookForm } from './NewWebhookForm';
import { SendTestSheet } from './SendTestSheet';

const PAGE_SIZE = 25;
const LIST_LABEL = 'Webhooks';
const MAX_EVENT_CHIPS = 3;

interface WebhookRow {
  readonly id: string;
  readonly name?: string;
  readonly url: string;
  readonly events?: readonly string[] | null;
  readonly status?: string;
  readonly created_at?: string;
}

interface WebhookList {
  readonly items?: readonly WebhookRow[] | null;
  readonly total?: number;
}

type Pending = { readonly kind: 'pause' | 'resume' | 'delete'; readonly hook: WebhookRow } | null;

/**
 * Access → Webhooks: addresses this company posts its events to. The webhook
 * functions own the rows (settings:configure); a webhook is paused, resumed,
 * or deleted, never edited through a generic save, and can be sent a test
 * event. The page lives in the URL; `n` adds a webhook.
 */
export default function WebhooksPage() {
  const toast = useToast();
  const formId = useId();
  const [page, setPage] = usePageParam();
  const [creating, setCreating] = useState(false);
  const [sheetOpen, setSheetOpen] = useState(false);
  const [draftDirty, setDraftDirty] = useState(false);
  const [pending, setPending] = useState<Pending>(null);
  const [testing, setTesting] = useState<WebhookRow | null>(null);
  const [busy, setBusy] = useState(false);
  const [allEvents, setAllEvents] = useScreenPref<boolean>('allEvents', false);
  const { guard, prompt } = useUnsavedChanges(sheetOpen && draftDirty);
  const closeSheet = () =>
    guard(() => {
      setDraftDirty(false);
      setSheetOpen(false);
    });

  const hooks = useErpResource(`access:webhooks:${page - 1}`, (signal) =>
    callErpFunction<WebhookList | null>('listWebhooks', { page, size: PAGE_SIZE }, signal),
  );
  const rows = hooks.data?.items ?? [];
  const total = hooks.data?.total ?? rows.length;
  const eventLimit = allEvents ? Number.POSITIVE_INFINITY : MAX_EVENT_CHIPS;
  const listRef = useRef<HTMLDivElement>(null);
  const rescue = useFocusRescue(listRef);

  const act = async () => {
    if (!pending) return;
    setBusy(true);
    try {
      if (pending.kind === 'delete') {
        await callErpFunction('deleteWebhook', { webhook_id: pending.hook.id });
        rescue();
        toast.push(`The webhook to ${hostOf(pending.hook.url)} is deleted`, 'success');
      } else {
        await callErpFunction('updateWebhook', {
          webhook_id: pending.hook.id,
          status: pending.kind === 'pause' ? 'disabled' : 'active',
        });
        toast.push(
          `The webhook to ${hostOf(pending.hook.url)} is ${pending.kind === 'pause' ? 'paused' : 'on again'}`,
          'success',
        );
      }
      invalidateErpResources('access:webhooks');
      setPending(null);
    } catch (err) {
      toast.push(errorText(err, 'Could not change the webhook.'), 'error');
    } finally {
      setBusy(false);
    }
  };

  const openSheet = () => setSheetOpen(true);
  const firstVisit =
    hooks.data !== undefined && !hooks.error && page === 1 && rows.length === 0 && total === 0;

  const columns: DataTableColumn<WebhookRow>[] = [
    {
      key: 'url',
      header: 'Endpoint',
      render: (hook) => (
        <div className="min-w-0">
          {hook.name && <p className="truncate font-medium text-ink">{hook.name}</p>}
          <span
            className={cn(
              'font-mono',
              hook.name ? cn(chromeText.xs, 'block truncate text-ink3') : 'text-ink',
            )}
            title={hook.url}
          >
            {hook.url}
          </span>
        </div>
      ),
    },
    {
      key: 'events',
      header: 'Sends',
      render: (hook) => {
        const events = hook.events ?? [];
        return (
          <span className="flex flex-wrap gap-1">
            {events.slice(0, eventLimit).map((event) => (
              <Chip key={event} icon={null}>
                {webhookEventLabel(event)}
              </Chip>
            ))}
            {events.length > eventLimit && (
              <Chip tone="muted" icon={null}>
                +{formatCount(events.length - eventLimit)}
              </Chip>
            )}
          </span>
        );
      },
    },
    {
      key: 'status',
      header: 'Status',
      render: (hook) => (
        <Chip tone={hook.status === 'active' ? 'good' : 'muted'} icon={null}>
          {hook.status === 'active' ? 'On' : 'Paused'}
        </Chip>
      ),
    },
    {
      key: 'created',
      header: 'Added',
      render: (hook) => <When value={hook.created_at} />,
    },
    {
      key: '__actions',
      header: 'Actions',
      headerHidden: true,
      align: 'right',
      render: (hook) => (
        <span className="inline-flex justify-end gap-1">
          <ButtonLink
            size="xs"
            variant="quiet"
            to={erpModulePath('access', `webhooks/${encodeURIComponent(hook.id)}`)}
            aria-label={`Deliveries to ${hostOf(hook.url)}`}
          >
            Deliveries
          </ButtonLink>
          <Btn
            size="xs"
            aria-label={`Send a test event to ${hostOf(hook.url)}`}
            onClick={() => setTesting(hook)}
          >
            Test
          </Btn>
          <Btn
            size="xs"
            aria-label={`${hook.status === 'active' ? 'Pause' : 'Resume'} the webhook to ${hostOf(hook.url)}`}
            onClick={() =>
              setPending({ kind: hook.status === 'active' ? 'pause' : 'resume', hook })
            }
          >
            {hook.status === 'active' ? 'Pause' : 'Resume'}
          </Btn>
          <Btn
            size="xs"
            variant="danger"
            aria-label={`Delete the webhook to ${hostOf(hook.url)}`}
            onClick={() => setPending({ kind: 'delete', hook })}
          >
            Delete
          </Btn>
        </span>
      ),
    },
  ];

  return (
    <ErpPage
      size="default"
      icon={WebhookIcon}
      eyebrow="People and access"
      title="Webhooks"
      description="Addresses this company posts its events to, as they happen."
      actions={
        <RefreshButton loading={hooks.loading} onClick={hooks.reload} updatedAt={hooks.updatedAt} />
      }
    >
      <ErpStack>
        <ErpStack tight>
          <ErpToolbar
            label="Webhook options"
            start={
              <p className={cn(chromeText.xs, 'text-ink3 tabular-nums')} aria-live="polite">
                {hooks.data ? showingOf(rows.length, total, 'webhook') : ''}
              </p>
            }
            end={
              <>
                <ErpSwitch
                  checked={allEvents}
                  onChange={setAllEvents}
                  label="Show every event"
                  hint={`Otherwise the first ${MAX_EVENT_CHIPS} per webhook`}
                />
                {!firstVisit && <NewButton noun="webhook" onClick={openSheet} />}
              </>
            }
          />
          {hooks.error && (
            <LoadFailed
              title="Webhooks could not load"
              error={hooks.error}
              onRetry={hooks.reload}
            />
          )}
          {(hooks.data || !hooks.error) && (
            <div ref={listRef} className="erp-stacked-records">
              {firstVisit ? (
                <EmptyStatePresentational
                  icon={WebhookIcon}
                  title="Add your first webhook"
                  description="A webhook tells another system when a sale, payment, or stock change happens."
                >
                  <NewButton noun="webhook" onClick={openSheet} />
                </EmptyStatePresentational>
              ) : (
                <DataTable
                  label={LIST_LABEL}
                  columns={columns}
                  rows={rows}
                  rowKey={(hook) => hook.id}
                  loading={hooks.loading}
                  failed={Boolean(hooks.error)}
                  empty={{ icon: <WebhookIcon />, title: 'No webhooks to show here' }}
                />
              )}
            </div>
          )}
          <ListPager
            page={page}
            total={total}
            size={PAGE_SIZE}
            label="Webhook pages"
            onPageChange={setPage}
          />
        </ErpStack>

        <DeadLetterQueue
          pageFailed={Boolean(hooks.error)}
          fallback={() => (listRef.current ? firstControl(listRef.current) : null)}
        />
      </ErpStack>

      <Sheet
        open={sheetOpen}
        onClose={creating ? () => undefined : closeSheet}
        title="New webhook"
        subtitle="Posts the events you choose to one address"
        footer={
          <>
            <Btn variant="quiet" disabled={creating} onClick={closeSheet}>
              Cancel
            </Btn>
            <Btn type="submit" form={formId} variant="primary" loading={creating}>
              Add webhook
            </Btn>
          </>
        }
      >
        {sheetOpen && (
          <NewWebhookForm
            formId={formId}
            onBusy={setCreating}
            onDirtyChange={setDraftDirty}
            onCreated={() => {
              setDraftDirty(false);
              setSheetOpen(false);
              toast.push('Webhook added', 'success');
            }}
          />
        )}
      </Sheet>
      {prompt}

      <SendTestSheet hook={testing} onClose={() => setTesting(null)} />

      <ConfirmDialog
        open={pending !== null}
        title={
          pending?.kind === 'delete'
            ? 'Delete this webhook?'
            : pending?.kind === 'pause'
              ? 'Pause this webhook?'
              : 'Turn this webhook back on?'
        }
        body={
          pending?.kind === 'delete'
            ? `Nothing more is sent to ${pending ? hostOf(pending.hook.url) : 'this address'}. This cannot be undone.`
            : pending?.kind === 'pause'
              ? `Events stop going to ${hostOf(pending.hook.url)} until you resume it.`
              : `Events go to ${pending ? hostOf(pending.hook.url) : 'this address'} again from now on.`
        }
        confirmLabel={
          pending?.kind === 'delete' ? 'Delete' : pending?.kind === 'pause' ? 'Pause' : 'Resume'
        }
        tone={pending?.kind === 'resume' ? 'primary' : 'danger'}
        busy={busy}
        onConfirm={() => void act()}
        onClose={() => setPending(null)}
      />
    </ErpPage>
  );
}
