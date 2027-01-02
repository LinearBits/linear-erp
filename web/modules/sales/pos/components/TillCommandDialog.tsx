import { useCallback, useId, useMemo, useRef, useState, type ReactNode } from 'react';
import {
  ArrowRightIcon,
  ClockIcon,
  FileSpreadsheetIcon,
  LockIcon,
  PlusIcon,
  SearchIcon,
  ShoppingCartIcon,
  StoreIcon,
  UserIcon,
  WalletIcon,
} from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  DialogStepTabs,
  EmptyState,
  focusRing,
  Notice,
  Skeleton,
  TextInput,
} from '@linearbits/sdk/ui';
import { pickRecordLabel, type ErpRecord } from '@erp/kit/entity';
import { countOf, formatCount, formatMoney } from '@erp/kit/format';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { ErpDialog } from '@erp/components/ErpDialog';
import { LoadFailed } from '@erp/components/HubParts';
import { shiftLength } from '../lib/liveTills';
import { useTillHold } from '../lib/tillHold';
import { useOpenTills, useRegisters } from '../lib/usePos';
import { TillCommandOpenForm } from './TillCommandOpenForm';

export interface ColleagueTill {
  readonly session: ErpRecord;
  readonly onReport: () => void;
  readonly onCloseTill: (() => void) | null;
  readonly onLeave: (() => void) | null;
}

type LauncherTab = 'floor' | 'open';

/**
 * Centered Till Command & Switcher Dialog.
 * Replaces sparse picker screens with a live floor overview + inline Quick-Open
 * Till tab (with float presets and visual denomination counter).
 */
export function TillCommandDialog({
  open = true,
  activeSessionId,
  colleague = null,
  gone = false,
  paired = false,
  terminalRegisterId,
  onPick,
  onClose,
  children,
}: {
  readonly open?: boolean | undefined;
  readonly activeSessionId?: string | undefined;
  readonly colleague?: ColleagueTill | null | undefined;
  readonly gone?: boolean | undefined;
  readonly paired?: boolean | undefined;
  readonly terminalRegisterId?: string | undefined;
  readonly onPick: (session: ErpRecord) => void;
  readonly onClose?: (() => void) | undefined;
  readonly children?: ReactNode;
}) {
  const openFormId = useId();
  const can = useErpCan();
  const currency = useErpCurrency();
  const holdOf = useTillHold();
  const tills = useOpenTills();
  const registers = useRegisters();
  const mayOpen = can('cashier_sessions:create');

  const openSessions = useMemo(() => tills.data?.items ?? [], [tills.data]);
  const allRegisters = useMemo(() => registers.data?.items ?? [], [registers.data]);
  const scopedRegisters = useMemo(
    () =>
      terminalRegisterId
        ? allRegisters.filter((r) => String(r.id ?? '') === terminalRegisterId)
        : allRegisters,
    [allRegisters, terminalRegisterId],
  );

  const [tab, setTab] = useState<LauncherTab>('floor');
  const [search, setSearch] = useState('');
  const [openRegId, setOpenRegId] = useState(terminalRegisterId ?? '');
  const [openBusy, setOpenBusy] = useState(false);
  const [hasApproval, setHasApproval] = useState(false);
  const clearApprovalRef = useRef<() => void>(() => undefined);
  const onApprovalChange = useCallback((has: boolean, clear: () => void) => {
    setHasApproval(has);
    clearApprovalRef.current = clear;
  }, []);

  const sessionByRegister = useMemo(() => {
    const map = new Map<string, ErpRecord>();
    for (const s of openSessions) {
      const rid = String(s['register_id'] ?? '');
      if (rid) map.set(rid, s);
    }
    return map;
  }, [openSessions]);

  const term = search.trim().toLowerCase();
  const visibleSessions = openSessions.filter((s) => {
    if (!term) return true;
    return [s['register_name'], s['session_number'], s['cashier_name']].some((v) =>
      String(v ?? '')
        .toLowerCase()
        .includes(term),
    );
  });
  const availableRegisters = scopedRegisters.filter((r) => {
    const rid = String(r.id ?? '');
    if (sessionByRegister.has(rid) || r['status'] === 'open') return false;
    if (!term) return true;
    return [r['name'], r['register_number'], r['location']].some((v) =>
      String(v ?? '')
        .toLowerCase()
        .includes(term),
    );
  });

  const colleaguesTillOnTerminal =
    terminalRegisterId !== undefined &&
    tills.data !== undefined &&
    openSessions.length === 0 &&
    scopedRegisters.some((r) => r['status'] === 'open');

  const money = (n: unknown) => {
    const v = Number(n);
    return Number.isFinite(v) ? formatMoney(v, currency) : '—';
  };

  const canDismiss = Boolean(onClose);
  const now = Date.now();

  return (
    <>
      <ErpDialog
        open={open}
        onClose={canDismiss ? onClose! : () => undefined}
        closeOnBackdrop={canDismiss}
        closeOnEscape={canDismiss}
        size="large"
        hue="emerald"
        title={
          colleague
            ? `${String(colleague.session['cashier_name'] ?? 'Colleague')}’s active till`
            : activeSessionId
              ? 'Switch register or till'
              : 'Till launcher'
        }
        subtitle={
          colleague
            ? `Only ${String(colleague.session['cashier_name'] ?? 'the shift owner')} sells on it; managers can review or close it.`
            : paired
              ? 'Resume your active shift or open this terminal register.'
              : 'Jump straight into an open till or open a register in one step.'
        }
        leading={
          <span className="grid size-8 place-items-center rounded-[var(--radius)] bg-[var(--eh-soft)] text-[var(--eh-ink)]">
            <StoreIcon className="size-4" aria-hidden="true" />
          </span>
        }
        tabs={
          !colleague && mayOpen && !colleaguesTillOnTerminal ? (
            <DialogStepTabs
              aria-label="Till launcher views"
              value={tab}
              surface="panel"
              onChange={(next) => setTab(next as LauncherTab)}
              items={[
                {
                  id: 'floor',
                  label: 'Active floor',
                  description:
                    openSessions.length > 0
                      ? countOf(openSessions.length, 'open till')
                      : 'Select or resume a shift',
                  badge: openSessions.length > 0 ? String(openSessions.length) : undefined,
                },
                {
                  id: 'open',
                  label: 'Open a till',
                  description: 'Set opening float & start selling',
                },
              ]}
            />
          ) : null
        }
        footer={
          colleague ? (
            <>
              {colleague.onLeave && (
                <Btn size="sm" variant="quiet" onClick={colleague.onLeave}>
                  Switch till
                </Btn>
              )}
              <Btn
                size="sm"
                variant="ghost"
                icon={<FileSpreadsheetIcon className="size-3.5" />}
                onClick={colleague.onReport}
              >
                Shift report
              </Btn>
              {colleague.onCloseTill && (
                <Btn
                  size="sm"
                  variant="primary"
                  icon={<LockIcon className="size-3.5" />}
                  onClick={colleague.onCloseTill}
                >
                  Count and close it
                </Btn>
              )}
            </>
          ) : tab === 'open' ? (
            <>
              <Btn size="sm" variant="quiet" onClick={() => setTab('floor')} disabled={openBusy}>
                Back to floor
              </Btn>
              {hasApproval ? (
                <Btn
                  size="sm"
                  variant="ghost"
                  onClick={() => clearApprovalRef.current()}
                  disabled={openBusy}
                >
                  Edit float
                </Btn>
              ) : (
                <Btn
                  size="sm"
                  type="submit"
                  form={openFormId}
                  variant="primary"
                  icon={<ShoppingCartIcon className="size-3.5" />}
                  loading={openBusy}
                >
                  {openBusy ? 'Opening…' : 'Open till & start selling'}
                </Btn>
              )}
            </>
          ) : (
            <>
              {canDismiss && (
                <Btn size="sm" variant="quiet" onClick={onClose}>
                  {activeSessionId ? 'Stay on current till' : 'Close'}
                </Btn>
              )}
              {mayOpen && !colleaguesTillOnTerminal && (
                <Btn
                  size="sm"
                  variant="primary"
                  icon={<PlusIcon className="size-3.5" />}
                  onClick={() => setTab('open')}
                >
                  Open a till
                </Btn>
              )}
            </>
          )
        }
      >
        {colleague ? (
          <div className="rounded-[var(--radius)] border border-edge bg-panel2/50 p-3.5">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div>
                <p className={cn(chromeText.title, 'm-0 text-ink')}>
                  {String(colleague.session['register_name'] ?? 'Register')}
                </p>
                <p className={cn(chromeText.xs, 'mt-0.5 text-ink3')}>
                  {String(colleague.session['session_number'] ?? '')} · Opened by{' '}
                  {String(colleague.session['cashier_name'] ?? 'a colleague')}
                </p>
              </div>
              <span
                className={cn(
                  chromeText.xs,
                  'rounded-full bg-warnbg px-2.5 py-0.5 font-medium text-warn',
                )}
              >
                In use
              </span>
            </div>
            <dl
              className={cn(
                chromeText.xs,
                'mt-3 grid grid-cols-3 gap-2 border-t border-edge pt-2.5',
              )}
            >
              <div>
                <dt className="text-ink3">Shift</dt>
                <dd className="m-0 mt-0.5 font-medium text-ink">
                  {shiftLength(colleague.session['opened_at'], now) || '—'}
                </dd>
              </div>
              <div>
                <dt className="text-ink3">Opening float</dt>
                <dd className="erp-num m-0 mt-0.5 font-medium text-ink">
                  {money(colleague.session['opening_balance'])}
                </dd>
              </div>
              <div>
                <dt className="text-ink3">Sales</dt>
                <dd className="erp-num m-0 mt-0.5 font-medium text-ink">
                  {money(colleague.session['total_sales'])}
                </dd>
              </div>
            </dl>
          </div>
        ) : tab === 'open' ? (
          <TillCommandOpenForm
            formId={openFormId}
            registers={scopedRegisters}
            registersError={registers.error}
            initialRegisterId={openRegId}
            terminalRegisterId={terminalRegisterId}
            onOpened={onPick}
            onBusyChange={setOpenBusy}
            onApprovalChange={onApprovalChange}
          />
        ) : (
          <div className="flex flex-col gap-3">
            {gone && !colleaguesTillOnTerminal && (
              <Notice
                badge="Closed"
                badgeTone="warning"
                title="That till is no longer open"
                description="Pick another open till below or open a fresh register."
              />
            )}
            {tills.error && (
              <LoadFailed
                bare
                title="Could not load open tills."
                error={tills.error}
                onRetry={tills.reload}
              />
            )}
            {(openSessions.length + availableRegisters.length > 4 || search) && (
              <div className="relative">
                <SearchIcon
                  aria-hidden="true"
                  className="pointer-events-none absolute start-2.5 top-1/2 size-3.5 -translate-y-1/2 text-ink3"
                />
                <TextInput
                  value={search}
                  onChange={(e) => setSearch(e.target.value)}
                  placeholder="Filter registers, sessions, or cashiers…"
                  aria-label="Filter tills"
                  className="h-8 ps-8 text-xs"
                />
              </div>
            )}

            {tills.loading && openSessions.length === 0 ? (
              <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
                {[0, 1].map((i) => (
                  <Skeleton key={i} className="h-24 w-full" ariaLabel="Loading tills" />
                ))}
              </div>
            ) : visibleSessions.length > 0 ? (
              <div className="flex flex-col gap-1.5">
                <p className={cn(chromeText.xs, 'm-0 font-medium text-ink3')}>
                  Open tills ({formatCount(visibleSessions.length)})
                </p>
                <ul
                  aria-label="Open tills"
                  className="m-0 grid list-none grid-cols-1 gap-2 p-0 sm:grid-cols-2"
                >
                  {visibleSessions.map((session) => {
                    const id = String(session.id ?? '');
                    const isActive = id === activeSessionId;
                    const hold = holdOf(session);
                    const duration = shiftLength(session['opened_at'], now);
                    const txCount = Number(session['total_transactions']);
                    return (
                      <li key={id}>
                        <button
                          tabIndex={0}
                          type="button"
                          onClick={() => onPick(session)}
                          className={cn(
                            focusRing,
                            'group flex w-full flex-col gap-2 rounded-[var(--radius)] border p-3 text-start transition-[color,background-color,border-color,transform] duration-150 active:scale-[0.99]',
                            isActive
                              ? 'border-[var(--eh-line)] bg-[var(--eh-soft)] ring-1 ring-accent/30'
                              : 'border-edge bg-panel hover:border-[var(--eh-line)] hover:bg-panel2/60',
                          )}
                        >
                          <div className="flex items-start justify-between gap-2">
                            <div className="min-w-0">
                              <div className="flex items-center gap-1.5">
                                <span className="size-2 shrink-0 rounded-full bg-good" />
                                <span
                                  className={cn(chromeText.sm, 'truncate font-semibold text-ink')}
                                >
                                  {String(session['register_name'] ?? 'Register')}
                                </span>
                              </div>
                              <p className={cn(chromeText.xs, 'm-0 mt-0.5 truncate text-ink3')}>
                                {String(session['session_number'] ?? '')}
                              </p>
                            </div>
                            <span className="inline-flex shrink-0 items-center gap-1 rounded-full bg-panel2 px-2 py-0.5 text-xs font-medium text-ink2">
                              {isActive ? 'Active' : hold === 'run' ? 'Resume' : 'Inspect'}
                              <ArrowRightIcon className="size-3 transition-transform group-hover:translate-x-0.5 rtl:-scale-x-100" />
                            </span>
                          </div>
                          <div
                            className={cn(
                              chromeText.xs,
                              'flex flex-wrap items-center gap-x-3 gap-y-1 text-ink2',
                            )}
                          >
                            <span className="inline-flex items-center gap-1 truncate">
                              <UserIcon className="size-3 text-ink3" />
                              {String(session['cashier_name'] ?? 'Cashier')}
                            </span>
                            {duration && (
                              <span className="inline-flex items-center gap-1 tabular-nums text-ink3">
                                <ClockIcon className="size-3" />
                                {duration}
                              </span>
                            )}
                          </div>
                          <div
                            className={cn(
                              chromeText.xs,
                              'flex items-center justify-between border-t border-edge/60 pt-1.5 tabular-nums',
                            )}
                          >
                            <span className="text-ink3">
                              Float{' '}
                              <strong className="text-ink">
                                {money(session['opening_balance'])}
                              </strong>
                            </span>
                            <span className="text-ink3">
                              {Number.isFinite(txCount) ? `${countOf(txCount, 'sale')} · ` : ''}
                              <strong className="text-ink">{money(session['total_sales'])}</strong>
                            </span>
                          </div>
                        </button>
                      </li>
                    );
                  })}
                </ul>
              </div>
            ) : colleaguesTillOnTerminal ? (
              <EmptyState
                className="py-6"
                icon={<WalletIcon />}
                title="A colleague’s till is still open here"
                hint="They close it on this register, or a supervisor or manager signs in and closes it for them."
                action={
                  <Btn
                    size="sm"
                    onClick={() => {
                      registers.reload();
                      tills.reload();
                    }}
                  >
                    Check again
                  </Btn>
                }
              />
            ) : (
              <EmptyState
                className="py-5"
                icon={<WalletIcon />}
                title="No till is open yet"
                hint="Select an available register below or click Open a till to start ringing sales."
              />
            )}

            {mayOpen && availableRegisters.length > 0 && (
              <div className="flex flex-col gap-1.5">
                <p className={cn(chromeText.xs, 'm-0 font-medium text-ink3')}>
                  Available registers ({formatCount(availableRegisters.length)})
                </p>
                <ul
                  aria-label="Available registers"
                  className="m-0 grid list-none grid-cols-1 gap-1.5 p-0 sm:grid-cols-2"
                >
                  {availableRegisters.map((reg) => {
                    const id = String(reg.id ?? '');
                    return (
                      <li key={id}>
                        <button
                          tabIndex={0}
                          type="button"
                          onClick={() => {
                            setOpenRegId(id);
                            setTab('open');
                          }}
                          className={cn(
                            focusRing,
                            'flex w-full items-center justify-between gap-2 rounded-[var(--radius)] border border-dashed border-edge bg-panel/60 px-3 py-2 text-start transition-[color,background-color,border-color,transform] duration-150 hover:border-[var(--eh-line)] hover:bg-panel2/60 active:scale-[0.99]',
                          )}
                        >
                          <div className="min-w-0">
                            <p className={cn(chromeText.sm, 'm-0 truncate font-medium text-ink')}>
                              {pickRecordLabel(reg)}
                            </p>
                            <p className={cn(chromeText.xs, 'm-0 truncate text-ink3')}>
                              {[reg['register_number'], reg['location']]
                                .filter(Boolean)
                                .join(' · ') || 'Closed register'}
                            </p>
                          </div>
                          <span
                            className={cn(
                              chromeText.xs,
                              'inline-flex shrink-0 items-center gap-1 font-medium text-[var(--eh-ink)]',
                            )}
                          >
                            <PlusIcon className="size-3.5" />
                            Open
                          </span>
                        </button>
                      </li>
                    );
                  })}
                </ul>
              </div>
            )}
          </div>
        )}
      </ErpDialog>
      {children}
    </>
  );
}
