import { useEffect, useRef, useState, type FormEvent } from 'react';
import { useQuery } from '@tanstack/react-query';
import { Loader2Icon, ShieldCheckIcon } from 'lucide-react';
import { Btn, chromeText, cn, Field, INPUT_CLS, RADIUS_SHELL } from '@linearbits/sdk/ui';
import { createRuntimeToken, type AppRuntime } from '@/lib/runtime/appRuntimeTypes';
import { useAppRuntime } from '@/lib/runtime/RuntimeContext';
import { LIVE_QUERY } from '@erp-platform/api/liveQuery';
import type { ErpRecord } from '@erp/kit/entity';
import { callErpFunction } from '@erp-platform/api/client';
import { ErpFormError } from '@erp/components/ErpFormError';
import { LogicFlowInlineLink } from '@erp/components/LogicFlowButton';
import { Segments } from '@erp/components/Segments';
import {
  approvalRefusal,
  approvalTarget,
  pollDelayMs,
  remoteOutcome,
  timeLeft,
  tokenFrom,
  type ApprovalNeed,
} from '../lib/approval';
import { errorText } from '../lib/errors';
import { useHoldIdleLock } from '../lib/useIdleLock';
import { ApproverPicker } from './ApproverPicker';

type Mode = 'remote' | 'pin';

type Remote =
  | { readonly kind: 'idle' }
  | { readonly kind: 'sending' }
  | {
      readonly kind: 'waiting';
      readonly id: string;
      readonly sentAt: number;
    }
  | { readonly kind: 'rejected'; readonly by: string; readonly why: string }
  | { readonly kind: 'expired' }
  | { readonly kind: 'cancelled' };

const MODES: readonly { value: Mode; label: string }[] = [
  { value: 'remote', label: 'Ask remotely' },
  { value: 'pin', label: 'Manager PIN' },
];

interface ManagerApprovalStore {
  /** The way last used on this till: a refused approval asks again the same way. */
  lastMode: Mode;
  /** The requests this till still has out, to take back when nobody is left to use the answer. */
  readonly openRequests: Set<string>;
}

const MANAGER_APPROVAL_TOKEN = createRuntimeToken<ManagerApprovalStore>('erp:pos-manager-approval');

function getApprovalStore(runtime: AppRuntime): ManagerApprovalStore {
  return runtime.get(MANAGER_APPROVAL_TOKEN, (rt) => {
    const state: ManagerApprovalStore = { lastMode: 'remote', openRequests: new Set() };
    rt.onAccountReset(() => {
      state.lastMode = 'remote';
      state.openRequests.clear();
    });
    return state;
  });
}

/** Withdraws every request still waiting (the till is locked or its page closed). */
export function withdrawTillRequests(runtime: AppRuntime): void {
  const { openRequests } = getApprovalStore(runtime);
  for (const id of openRequests) {
    void callErpFunction('claimPosRemoteApproval', { id, cancel: true }, undefined, {
      keepalive: true,
    }).catch(() => undefined);
  }
  openRequests.clear();
}

/**
 * "Ask a manager" for a till step over the cashier's limit. The manager can
 * send an approval from their own device (the request waits up to 10 minutes
 * and the till collects the token once), or approve here with their PIN, which
 * is sent once and never kept. Whichever comes first counts: the PIN stays
 * open while a request is out, and a request left behind is withdrawn.
 */
export function ManagerApproval({
  need,
  session,
  reason,
  money,
  onApproved,
}: {
  readonly need: ApprovalNeed;
  readonly session: ErpRecord;
  /** Why the cashier asks (a discount's reason), shown to the manager. */
  readonly reason?: string | undefined;
  readonly money: (n: number) => string;
  /** Called with the token; the caller retries the step with it. */
  readonly onApproved: (token: string) => void;
}) {
  const runtime = useAppRuntime();
  const store = getApprovalStore(runtime);
  const [mode, setMode] = useState<Mode>(() => store.lastMode);
  const [remote, setRemote] = useState<Remote>({ kind: 'idle' });
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [now, setNow] = useState(() => Date.now());
  const [employeeId, setEmployeeId] = useState('');
  const [pin, setPin] = useState('');
  const approvedRef = useRef(onApproved);
  approvedRef.current = onApproved;
  const waitingId = remote.kind === 'waiting' ? remote.id : null;
  useHoldIdleLock(waitingId !== null);
  /** The error on screen is a failed poll's: it goes once the server answers again. */
  const lostTouch = useRef(false);

  // Poll the request until a manager answers, it runs out, or the cashier withdraws it.
  const pollQuery = useQuery(
    {
      queryKey: ['erp', 'pos', 'remote-approval', waitingId],
      queryFn: async () =>
        remoteOutcome(await callErpFunction('claimPosRemoteApproval', { id: waitingId })),
      enabled: Boolean(waitingId),
      // The first look comes after the first delay: nobody answers at once.
      initialData: remoteOutcome(null),
      ...LIVE_QUERY,
      refetchInterval: ({ state }) => pollDelayMs(state.dataUpdateCount + state.errorUpdateCount),
      refetchIntervalInBackground: true,
    },
    runtime.queryClient,
  );

  useEffect(() => {
    if (!waitingId) return;
    if (pollQuery.isError) {
      lostTouch.current = true;
      setError(errorText(pollQuery.error, 'Lost touch with the server; still waiting.'));
      return;
    }
    const outcome = pollQuery.data;
    if (!outcome) return;
    if (lostTouch.current) {
      lostTouch.current = false;
      setError(null);
    }
    if (outcome.status === 'pending') return;
    store.openRequests.delete(waitingId);
    if (outcome.status === 'approved' && outcome.token) {
      setRemote({ kind: 'idle' });
      approvedRef.current(outcome.token);
    } else if (outcome.status === 'rejected')
      setRemote({ kind: 'rejected', by: outcome.decidedBy, why: outcome.reason });
    else if (outcome.status === 'expired') setRemote({ kind: 'expired' });
    else if (outcome.status === 'cancelled') setRemote({ kind: 'cancelled' });
  }, [waitingId, store, pollQuery.data, pollQuery.isError, pollQuery.error]);

  useEffect(() => {
    if (!waitingId) return;
    const tick = window.setInterval(() => setNow(Date.now()), 1000);
    return () => window.clearInterval(tick);
  }, [waitingId]);
  // A request nobody can use any more leaves the managers' list: this panel is
  // the only one asking, so its request is the till's only one.
  useEffect(() => {
    const onHide = () => withdrawTillRequests(runtime);
    window.addEventListener('pagehide', onHide);
    return () => {
      window.removeEventListener('pagehide', onHide);
      withdrawTillRequests(runtime);
    };
  }, [runtime]);

  const send = async () => {
    setError(null);
    setRemote({ kind: 'sending' });
    try {
      const res = await callErpFunction<Record<string, unknown> | null>(
        'requestPosRemoteApproval',
        {
          ...approvalTarget(need),
          metadata: {
            register_id: String(session['register_id'] ?? ''),
            register_name: String(session['register_name'] ?? ''),
            ...(reason?.trim() ? { reason: reason.trim() } : {}),
            ...(need.rule ? { rule: need.rule.key } : {}),
          },
        },
      );
      const id = typeof res?.['id'] === 'string' ? res['id'] : '';
      if (!id) throw new Error('The request was not recorded. Try again.');
      store.openRequests.add(id);
      setNow(Date.now());
      setRemote({ kind: 'waiting', id, sentAt: Date.now() });
    } catch (err) {
      setRemote({ kind: 'idle' });
      setError(errorText(err, 'The request was not sent.'));
    }
  };

  const withdraw = () => {
    if (remote.kind !== 'waiting') return;
    withdrawTillRequests(runtime);
    setRemote({ kind: 'cancelled' });
  };

  const approveWithPin = async (event: FormEvent) => {
    event.preventDefault();
    // The panel can sit inside the step's own form (a return): this submit is the approval's alone.
    event.stopPropagation();
    setBusy(true);
    setError(null);
    try {
      const token = tokenFrom(
        await callErpFunction('verifyEmployeePIN', {
          employee_id: employeeId,
          pin: pin.trim(),
          approver_role_filter: 'approver',
          register_id: String(session['register_id'] ?? ''),
          ...approvalTarget(need),
        }),
      );
      if (!token) throw new Error('That PIN did not return an approval. Try again.');
      onApproved(token);
    } catch (err) {
      setError(approvalRefusal(err, 'The manager could not approve this.'));
    } finally {
      // Used once: never left in the form.
      setPin('');
      setBusy(false);
    }
  };

  return (
    <section
      aria-label="Manager approval"
      className={cn(
        RADIUS_SHELL,
        'mt-3 flex flex-col gap-2.5 border border-[var(--eh-line)] bg-[var(--eh-soft)] p-3',
      )}
    >
      <header className="flex items-start gap-2.5">
        <span aria-hidden="true" className="erp-chip erp-chip--solid size-8">
          <ShieldCheckIcon aria-hidden="true" className="size-4" />
        </span>
        <div className="min-w-0 flex-1">
          <h3 className={cn(chromeText.sm, 'font-semibold text-ink')}>
            {need.title}
            {need.amount !== null && (
              <span className="ms-1.5 font-medium text-[var(--eh-ink)] tabular-nums">
                {money(need.amount)}
              </span>
            )}
          </h3>
          <p className={cn(chromeText.xs, 'flex flex-wrap items-center gap-x-2 gap-y-1 text-ink2')}>
            <span>
              {need.refused || need.rule
                ? need.message
                : 'A manager or supervisor approves this one step; the till then finishes it.'}
            </span>
            {need.rule && (
              <LogicFlowInlineLink
                target={{ kind: 'rule', id: need.rule.key, title: need.rule.title }}
              >
                See the rule
              </LogicFlowInlineLink>
            )}
          </p>
        </div>
      </header>

      <Segments
        label="How the manager approves"
        options={MODES}
        value={mode}
        onChange={(next) => {
          store.lastMode = next;
          setMode(next);
          setError(null);
        }}
      />
      {error && <ErpFormError>{error}</ErpFormError>}

      {mode === 'remote' &&
        (remote.kind === 'waiting' ? (
          <div className="flex flex-wrap items-center gap-2" aria-live="polite">
            <Loader2Icon
              aria-hidden="true"
              className="size-4 animate-spin text-[var(--eh-ink)] motion-reduce:animate-none"
            />
            <p className={cn(chromeText.sm, 'flex-1 text-ink')}>
              Waiting for a manager ·{' '}
              <span className="tabular-nums">{timeLeft(remote.sentAt, now)}</span> left
              <span className={cn(chromeText.xs, 'block text-ink3')}>
                They approve it in Point of sale → Till approvals, on any device.
              </span>
            </p>
            <Btn size="sm" variant="quiet" onClick={withdraw}>
              Withdraw
            </Btn>
          </div>
        ) : (
          <div className="flex flex-wrap items-center gap-2">
            <p className={cn(chromeText.sm, 'flex-1 text-ink2')} aria-live="polite">
              {remote.kind === 'rejected'
                ? `${remote.by || 'The manager'} turned it down${remote.why ? `: “${remote.why}”` : '.'}`
                : remote.kind === 'expired'
                  ? 'Nobody answered within 10 minutes.'
                  : remote.kind === 'cancelled'
                    ? 'Request withdrawn.'
                    : 'Send it to the managers on duty; the till waits for the answer.'}
            </p>
            <Btn
              size="sm"
              variant="primary"
              loading={remote.kind === 'sending'}
              onClick={() => void send()}
            >
              {remote.kind === 'sending'
                ? 'Sending…'
                : remote.kind === 'idle'
                  ? 'Ask a manager'
                  : 'Ask again'}
            </Btn>
          </div>
        ))}

      {mode === 'pin' && (
        <form className="flex flex-col gap-2" onSubmit={(e) => void approveWithPin(e)}>
          <div className="flex flex-col gap-1.5">
            <p aria-hidden="true" className={cn(chromeText.xs, 'm-0 font-medium text-ink2')}>
              Who approves
              {remote.kind === 'waiting' && (
                <span className="font-normal text-ink3">
                  {' '}
                  · the request you sent still waits too
                </span>
              )}
            </p>
            <ApproverPicker value={employeeId} onChange={setEmployeeId} />
          </div>
          <Field label="Their PIN">
            <input
              type="password"
              inputMode="numeric"
              autoComplete="off"
              value={pin}
              onChange={(e) => setPin(e.target.value)}
              className={cn(INPUT_CLS, 'shared-text-input tracking-[0.3em]')}
            />
          </Field>
          <Btn
            type="submit"
            size="sm"
            variant="primary"
            className="self-end"
            disabled={!employeeId || pin.trim().length < 4}
            loading={busy}
          >
            {busy ? 'Checking…' : 'Approve'}
          </Btn>
        </form>
      )}
    </section>
  );
}
