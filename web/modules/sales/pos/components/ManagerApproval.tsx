import { useEffect, useRef, useState, type FormEvent } from 'react';
import { Loader2, ShieldCheck } from 'lucide-react';
import { Btn, chromeText, cn, Field, INPUT_CLS, RADIUS_SHELL } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { callErpFunction } from '@erp-platform/api/client';
import { ErpFormError } from '@erp/components/ErpFormError';
import { RefPicker } from '@erp/components/RefPicker';
import { Segments } from '@erp/components/Segments';
import {
  approvalTarget,
  pollDelayMs,
  remoteOutcome,
  timeLeft,
  tokenFrom,
  type ApprovalNeed,
} from '../lib/approval';
import { errorText } from '../lib/errors';

type Mode = 'remote' | 'pin' | 'password';

type Remote =
  | { readonly kind: 'idle' }
  | { readonly kind: 'sending' }
  | {
      readonly kind: 'waiting';
      readonly id: string;
      readonly sentAt: number;
      readonly attempt: number;
    }
  | { readonly kind: 'rejected'; readonly by: string }
  | { readonly kind: 'expired' }
  | { readonly kind: 'cancelled' };

const MODES: readonly { value: Mode; label: string }[] = [
  { value: 'remote', label: 'Ask remotely' },
  { value: 'pin', label: 'Manager PIN' },
  { value: 'password', label: 'Email and password' },
];

/**
 * "Ask a manager" for a till step over the cashier's limit. The manager can
 * send an approval from their own device (the request waits up to 10 minutes
 * and the till collects the token once), or approve here with their PIN or
 * their email and password. Credentials are sent once and never kept.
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
  const [mode, setMode] = useState<Mode>('remote');
  const [remote, setRemote] = useState<Remote>({ kind: 'idle' });
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [now, setNow] = useState(() => Date.now());
  const [employeeId, setEmployeeId] = useState('');
  const [pin, setPin] = useState('');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [mfa, setMfa] = useState('');
  const approvedRef = useRef(onApproved);
  approvedRef.current = onApproved;
  const waitingId = remote.kind === 'waiting' ? remote.id : null;
  // The request still open on the server, withdrawn if the till moves on without an answer.
  const openRequest = useRef<string | null>(null);
  openRequest.current = waitingId;
  /** The error on screen is a failed poll's: it goes once the server answers again. */
  const lostTouch = useRef(false);

  // Poll the request until a manager answers, it runs out, or the cashier withdraws it.
  useEffect(() => {
    if (remote.kind !== 'waiting') return;
    let live = true;
    const poll = async () => {
      try {
        const outcome = remoteOutcome(
          await callErpFunction('claimPosRemoteApproval', { id: remote.id }),
        );
        if (!live) return;
        if (lostTouch.current) {
          lostTouch.current = false;
          setError(null);
        }
        if (outcome.status !== 'pending') openRequest.current = null;
        if (outcome.status === 'approved' && outcome.token) {
          setRemote({ kind: 'idle' });
          approvedRef.current(outcome.token);
        } else if (outcome.status === 'rejected')
          setRemote({ kind: 'rejected', by: outcome.decidedBy });
        else if (outcome.status === 'expired') setRemote({ kind: 'expired' });
        else if (outcome.status === 'cancelled') setRemote({ kind: 'cancelled' });
        else setRemote({ ...remote, attempt: remote.attempt + 1 });
      } catch (err) {
        if (!live) return;
        lostTouch.current = true;
        setError(errorText(err, 'Lost touch with the server; still waiting.'));
        setRemote({ ...remote, attempt: remote.attempt + 1 });
      }
    };
    const timer = window.setTimeout(() => void poll(), pollDelayMs(remote.attempt));
    return () => {
      live = false;
      window.clearTimeout(timer);
    };
  }, [remote]);

  useEffect(() => {
    if (!waitingId) return;
    const tick = window.setInterval(() => setNow(Date.now()), 1000);
    return () => window.clearInterval(tick);
  }, [waitingId]);
  useEffect(
    () => () => {
      const id = openRequest.current;
      if (id)
        void callErpFunction('claimPosRemoteApproval', { id, cancel: true }).catch(() => undefined);
    },
    [],
  );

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
          },
        },
      );
      const id = typeof res?.['id'] === 'string' ? res['id'] : '';
      if (!id) throw new Error('The request was not recorded. Try again.');
      setNow(Date.now());
      setRemote({ kind: 'waiting', id, sentAt: Date.now(), attempt: 0 });
    } catch (err) {
      setRemote({ kind: 'idle' });
      setError(errorText(err, 'The request was not sent.'));
    }
  };

  const withdraw = () => {
    if (remote.kind !== 'waiting') return;
    openRequest.current = null;
    void callErpFunction('claimPosRemoteApproval', { id: remote.id, cancel: true }).catch(
      () => undefined,
    );
    setRemote({ kind: 'cancelled' });
  };

  const verify = async (event: FormEvent, fn: string, body: Record<string, unknown>) => {
    event.preventDefault();
    // The panel can sit inside the step's own form (a return): this submit is the approval's alone.
    event.stopPropagation();
    setBusy(true);
    setError(null);
    try {
      const token = tokenFrom(
        await callErpFunction(fn, {
          ...body,
          approver_role_filter: 'approver',
          ...approvalTarget(need),
        }),
      );
      if (!token) throw new Error('That sign-in did not return an approval. Try again.');
      onApproved(token);
    } catch (err) {
      setError(errorText(err, 'The manager could not approve this.'));
    } finally {
      // Credentials are used once: never left in the form.
      setPin('');
      setPassword('');
      setMfa('');
      setBusy(false);
    }
  };

  const waiting = remote.kind === 'waiting' || remote.kind === 'sending';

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
          <ShieldCheck aria-hidden="true" className="size-4" />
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
          <p className={cn(chromeText.xs, 'text-ink2')}>
            {need.refused
              ? need.message
              : 'A manager or supervisor approves this one step; the till then finishes it.'}
          </p>
        </div>
      </header>

      <Segments
        label="How the manager approves"
        options={MODES}
        value={mode}
        onChange={(next) => {
          if (!waiting) {
            setMode(next);
            setError(null);
          }
        }}
      />
      {error && <ErpFormError>{error}</ErpFormError>}

      {mode === 'remote' &&
        (remote.kind === 'waiting' ? (
          <div className="flex flex-wrap items-center gap-2" aria-live="polite">
            <Loader2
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
                ? `${remote.by || 'The manager'} turned it down.`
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
        <form
          className="flex flex-col gap-2"
          onSubmit={(e) =>
            void verify(e, 'verifyEmployeePIN', { employee_id: employeeId, pin: pin.trim() })
          }
        >
          <Field label="Manager">
            <RefPicker
              entity="Employee"
              name="approval-manager"
              label="Manager"
              value={employeeId}
              onChange={setEmployeeId}
              placeholder="Find the manager"
            />
          </Field>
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

      {mode === 'password' && (
        <form
          className="flex flex-col gap-2"
          autoComplete="off"
          onSubmit={(e) =>
            void verify(e, 'verifyManagerCredentials', {
              email: email.trim(),
              password,
              ...(mfa.trim() ? { mfa_code: mfa.trim() } : {}),
            })
          }
        >
          <p className={cn(chromeText.xs, 'text-ink3')}>
            For managers with an ERP email and password. It checks them without signing anyone in or
            out of this till.
          </p>
          <Field label="Manager's email">
            <input
              type="email"
              autoComplete="off"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              className={cn(INPUT_CLS, 'shared-text-input')}
            />
          </Field>
          <Field label="Password">
            <input
              type="password"
              autoComplete="off"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              className={cn(INPUT_CLS, 'shared-text-input')}
            />
          </Field>
          <Field label="Authenticator code" hint="Only if their account uses one.">
            <input
              inputMode="numeric"
              autoComplete="off"
              value={mfa}
              onChange={(e) => setMfa(e.target.value)}
              className={cn(INPUT_CLS, 'shared-text-input')}
            />
          </Field>
          <Btn
            type="submit"
            size="sm"
            variant="primary"
            className="self-end"
            disabled={!email.trim() || !password}
            loading={busy}
          >
            {busy ? 'Checking…' : 'Approve'}
          </Btn>
        </form>
      )}
    </section>
  );
}
