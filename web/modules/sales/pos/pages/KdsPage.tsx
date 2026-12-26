import { useEffect, useRef, useState } from 'react';
import {
  ChefHatIcon,
  CheckIcon,
  Maximize2Icon,
  Minimize2Icon,
  PrinterIcon,
  RotateCcwIcon,
  XIcon,
} from 'lucide-react';
import { Btn, Chip, chromeText, cn, EmptyState, Skeleton, useToast } from '@linearbits/sdk/ui';
import { formatTime } from '@erp/kit/format';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpGrid, ErpStack, ErpSwitch, ErpToolbar } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import { errorText } from '../lib/errors';
import { kitchenTicketPrint, printKitchenTicket } from '../lib/hardware/kitchenTicket';
import {
  bumpKitchenTicket,
  getActiveKitchenTickets,
  recallKitchenTicket,
  updateKitchenTicketStatus,
  type KitchenTicketRecord,
  type KitchenTicketStatus,
} from '../lib/posHospitalityApi';
import { orderTypeLabel, readTableService } from '../lib/tableService';

const STATUS_TONE: Readonly<Record<KitchenTicketStatus, 'accent' | 'warn' | 'good' | 'muted'>> = {
  new: 'accent',
  in_prep: 'warn',
  ready: 'good',
  served: 'muted',
  cancelled: 'muted',
};

function elapsedLabel(firedAt: string): { readonly label: string; readonly late: boolean } {
  const ts = Date.parse(firedAt);
  if (Number.isNaN(ts)) return { label: 'Now', late: false };
  const mins = Math.max(0, Math.floor((Date.now() - ts) / 60_000));
  return { label: mins === 0 ? '<1m' : `${mins}m`, late: mins >= 10 };
}

/** Kitchen Display System (`/erp/pos/kds`): live kitchen queue with bump, recall, and station filters. */
export default function KdsPage() {
  const toast = useToast();
  const [station, setStation] = useState('all');
  const [includeServed, setIncludeServed] = useState(false);
  const [autoRefresh, setAutoRefresh] = useState(true);
  const [fullscreen, setFullscreen] = useState(false);
  const [busyId, setBusyId] = useState<string | null>(null);

  const tickets = useErpResource(`pos:kds:${station}:${includeServed ? '1' : '0'}`, (signal) =>
    getActiveKitchenTickets(
      {
        station: station === 'all' ? undefined : station,
        includeServed,
      },
      signal,
    ),
  );

  const reloadRef = useRef(tickets.reload);
  reloadRef.current = tickets.reload;

  useEffect(() => {
    if (!autoRefresh) return;
    const refresh = () => {
      if (document.visibilityState === 'visible') reloadRef.current();
    };
    const id = window.setInterval(refresh, 10_000);
    // A display brought back to the front shows the queue as it is now, not up to 10s late.
    document.addEventListener('visibilitychange', refresh);
    return () => {
      window.clearInterval(id);
      document.removeEventListener('visibilitychange', refresh);
    };
  }, [autoRefresh]);

  const act = async (ticketId: string, fn: () => Promise<void>, label: string) => {
    setBusyId(ticketId);
    try {
      await fn();
      toast.push(label, 'success');
      invalidateErpResources('pos:hospitality-floor');
      tickets.reload();
    } catch (err) {
      toast.push(errorText(err, 'Could not update kitchen ticket.'), 'error');
    } finally {
      setBusyId(null);
    }
  };

  const printCopy = async (ticket: KitchenTicketRecord) => {
    setBusyId(ticket.id);
    try {
      await printKitchenTicket(
        kitchenTicketPrint(ticket, ticket.items),
        await readTableService(ticket.register_id ?? ''),
        { copy: true },
      );
      toast.push(`Ticket ${ticket.ticket_number} printed`, 'success');
    } catch (err) {
      toast.push(
        `Ticket ${ticket.ticket_number} did not print: ${errorText(err, 'the printer did not answer')}.`,
        'error',
      );
    } finally {
      setBusyId(null);
    }
  };

  const rows = tickets.data ?? [];

  return (
    <div className={fullscreen ? 'fixed inset-0 z-40 overflow-y-auto bg-canvas p-3' : 'contents'}>
      <ErpPage
        size="full"
        icon={ChefHatIcon}
        eyebrow="Point of sale"
        title="Kitchen display"
        description="Live kitchen tickets fired from hospitality registers: bump dishes as they cook, mark ready, or recall."
        actions={
          <>
            <RefreshButton
              loading={tickets.loading}
              onClick={tickets.reload}
              updatedAt={tickets.updatedAt}
            />
            <Btn
              variant={fullscreen ? 'primary' : 'quiet'}
              icon={
                fullscreen ? (
                  <Minimize2Icon className="size-3.5" />
                ) : (
                  <Maximize2Icon className="size-3.5" />
                )
              }
              onClick={() => setFullscreen((v) => !v)}
            >
              {fullscreen ? 'Exit KDS fullscreen' : 'Fullscreen KDS'}
            </Btn>
          </>
        }
      >
        <ErpStack>
          <ErpToolbar
            label="Kitchen filters"
            align="center"
            start={
              <Segments<string>
                label="Station"
                value={station}
                onChange={setStation}
                options={[
                  { value: 'all', label: 'All stations' },
                  { value: 'kitchen', label: 'Kitchen' },
                  { value: 'grill', label: 'Grill' },
                  { value: 'bar', label: 'Bar' },
                  { value: 'pastry', label: 'Pastry' },
                ]}
              />
            }
            end={
              <div className="flex flex-wrap items-center gap-4">
                <ErpSwitch
                  checked={autoRefresh}
                  onChange={setAutoRefresh}
                  label="10s auto-refresh"
                />
                <ErpSwitch
                  checked={includeServed}
                  onChange={setIncludeServed}
                  label="Show served"
                />
              </div>
            }
          />
          {tickets.error && !tickets.data ? (
            <LoadFailed
              title="Could not load kitchen queue"
              error={tickets.error}
              onRetry={tickets.reload}
            />
          ) : tickets.loading && !tickets.data ? (
            <Skeleton className="h-48 w-full" ariaLabel="Loading kitchen tickets" />
          ) : rows.length === 0 ? (
            <EmptyState
              icon={<ChefHatIcon />}
              title="No active kitchen tickets"
              hint="Orders fired to the kitchen from a hospitality till appear here automatically."
            />
          ) : (
            <ErpGrid min="19rem" align="start" label="Active kitchen tickets">
              {rows.map((ticket: KitchenTicketRecord) => {
                const wait = elapsedLabel(ticket.fired_at);
                const busy = busyId === ticket.id;
                return (
                  <article
                    key={ticket.id}
                    className="flex flex-col gap-3 rounded-lg border border-edge bg-panel p-3.5"
                  >
                    <div className="flex items-start justify-between gap-2">
                      <div>
                        <p className={cn(chromeText.title, 'font-semibold text-ink')}>
                          {ticket.table_label || ticket.ticket_number}
                        </p>
                        <p className={cn(chromeText.xs, 'text-ink3')}>
                          {ticket.ticket_number} · {ticket.station.toUpperCase()} ·{' '}
                          {ticket.course.toUpperCase()}
                          {orderTypeLabel(ticket.order_type) &&
                          orderTypeLabel(ticket.order_type) !== ticket.table_label
                            ? ` · ${orderTypeLabel(ticket.order_type)}`
                            : ''}
                          {ticket.fired_at ? ` · ${formatTime(ticket.fired_at)}` : ''}
                        </p>
                      </div>
                      <div className="flex flex-col items-end gap-1">
                        <Chip tone={STATUS_TONE[ticket.status] ?? 'muted'}>
                          {ticket.status.replace('_', ' ')}
                        </Chip>
                        <Chip tone={wait.late ? 'bad' : 'muted'}>{wait.label}</Chip>
                      </div>
                    </div>
                    <ul className="flex flex-col divide-y divide-edge border-t border-b border-edge py-1">
                      {ticket.items.map((item) => (
                        <li key={item.id} className="flex flex-col gap-0.5 py-1.5">
                          <span className={cn(chromeText.sm, 'font-medium text-ink')}>
                            {item.quantity} × {item.product_name}{' '}
                            <span className={cn(chromeText.xs, 'text-ink3')}>
                              (Seat {item.seat_number} · {item.course})
                            </span>
                          </span>
                          {item.modifiers?.length > 0 && (
                            <span className={cn(chromeText.xs, 'text-[var(--eh-ink)]')}>
                              + {item.modifiers.map((m) => m.name).join(', ')}
                            </span>
                          )}
                          {item.kitchen_notes && (
                            <span className={cn(chromeText.xs, 'italic text-warn')}>
                              Note: {item.kitchen_notes}
                            </span>
                          )}
                        </li>
                      ))}
                    </ul>
                    {ticket.notes && (
                      <p className={cn(chromeText.xs, 'rounded bg-well px-2 py-1 text-ink2')}>
                        {ticket.notes}
                      </p>
                    )}
                    <div className="flex flex-wrap items-center gap-1.5">
                      {ticket.status === 'new' && (
                        <Btn
                          size="xs"
                          variant="ghost"
                          disabled={busy}
                          onClick={() =>
                            void act(
                              ticket.id,
                              () => updateKitchenTicketStatus(ticket.id, 'in_prep'),
                              'Ticket marked in prep',
                            )
                          }
                        >
                          Start prep
                        </Btn>
                      )}
                      {ticket.status !== 'served' && (
                        <Btn
                          size="xs"
                          variant="primary"
                          icon={<CheckIcon className="size-3.5" />}
                          disabled={busy}
                          onClick={() =>
                            void act(
                              ticket.id,
                              () => bumpKitchenTicket(ticket.id, ticket.status === 'ready'),
                              ticket.status === 'ready' ? 'Ticket bumped' : 'Ticket advanced',
                            )
                          }
                        >
                          {ticket.status === 'ready' ? 'Bump (Served)' : 'Bump'}
                        </Btn>
                      )}
                      {(ticket.status === 'ready' || ticket.status === 'served') && (
                        <Btn
                          size="xs"
                          variant="quiet"
                          icon={<RotateCcwIcon className="size-3.5" />}
                          disabled={busy}
                          onClick={() =>
                            void act(
                              ticket.id,
                              () => recallKitchenTicket(ticket.id),
                              'Ticket recalled to kitchen',
                            )
                          }
                        >
                          Recall
                        </Btn>
                      )}
                      <Btn
                        size="xs"
                        variant="quiet"
                        icon={<PrinterIcon className="size-3.5" />}
                        disabled={busy}
                        aria-label={`Print ticket ${ticket.ticket_number}`}
                        onClick={() => void printCopy(ticket)}
                      >
                        Print
                      </Btn>
                      {(ticket.status === 'new' || ticket.status === 'in_prep') && (
                        <Btn
                          size="xs"
                          variant="quiet"
                          icon={<XIcon className="size-3.5" />}
                          disabled={busy}
                          onClick={() =>
                            void act(
                              ticket.id,
                              () => updateKitchenTicketStatus(ticket.id, 'cancelled'),
                              'Ticket cancelled',
                            )
                          }
                        >
                          Cancel
                        </Btn>
                      )}
                    </div>
                  </article>
                );
              })}
            </ErpGrid>
          )}
        </ErpStack>
      </ErpPage>
    </div>
  );
}
