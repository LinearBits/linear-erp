import { useEffect, useRef, useState, type FormEvent } from 'react';
import { useQuery } from '@tanstack/react-query';
import { Btn, chromeText, cn, Field, INPUT_CLS } from '@linearbits/sdk/ui';
import { useAppRuntime } from '@/lib/runtime/RuntimeContext';
import { callErpFunction } from '@erp-platform/api/client';
import { RefPicker } from '@erp/components/RefPicker';
import { Segments } from '@erp/components/Segments';
import {
  approvalTokenFrom,
  claimIsFinal,
  pettyApprovalTarget,
  pollDelayMs,
  remoteOutcome,
  type PettyApprovalNeed,
} from '../lib/pettyApproval';
import { Notice } from './Notice';

type Mode = 'remote' | 'pin';

type Remote =
  | { readonly kind: 'idle' | 'sending' | 'expired' | 'cancelled' | 'stopped' }
  | { readonly kind: 'waiting'; readonly id: string; readonly attempt: number }
  | { readonly kind: 'rejected'; readonly by: string };

const MODES: readonly { readonly value: Mode; readonly label: string }[] = [
  { value: 'remote', label: 'Ask remotely' },
  { value: 'pin', label: 'Manager PIN' },
];

const messageOf = (err: unknown, fallback: string) =>
  err instanceof Error && err.message ? err.message : fallback;

/**
 * Asks a manager to approve one petty cash payout: from their own device (the
 * request waits up to 10 minutes) or here with their PIN, which is sent once
 * and never kept. `onApproved` gets the token; the caller sends the payout
 * again with it. Once the panel is gone (the amount or session changed, the
 * sheet closed) an answer still on its way is not handed over, and a request
 * recorded by then is withdrawn.
 */
export function PettyCashApproval({
  need,
  registerId,
  reason,
  money,
  onApproved,
}: {
  readonly need: PettyApprovalNeed;
  readonly registerId?: string | undefined;
  /** What the payout is for, shown to the manager. */
  readonly reason?: string | undefined;
  readonly money: (value: number) => string;
  readonly onApproved: (token: string) => void;
}) {
  const [mode, setMode] = useState<Mode>('remote');
  const [remote, setRemote] = useState<Remote>({ kind: 'idle' });
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [employeeId, setEmployeeId] = useState('');
  const [pin, setPin] = useState('');
  const approved = useRef(onApproved);
  approved.current = onApproved;
  const mounted = useRef(true);
  // The request still open on the server, withdrawn if the sheet moves on without an answer.
  const openRequest = useRef<string | null>(null);
  openRequest.current = remote.kind === 'waiting' ? remote.id : null;

  const { queryClient } = useAppRuntime();
  const waitingId = remote.kind === 'waiting' ? remote.id : null;
  const waitingAttempt = remote.kind === 'waiting' ? remote.attempt : 0;

  const pollQuery = useQuery(
    {
      queryKey: ['erp', 'petty-cash', 'remote-approval', waitingId],
      queryFn: async () =>
        remoteOutcome(await callErpFunction('claimPosRemoteApproval', { id: waitingId })),
      enabled: Boolean(waitingId),
      retry: false,
      refetchInterval: () => pollDelayMs(waitingAttempt),
      refetchIntervalInBackground: true,
    },
    queryClient,
  );

  useEffect(() => {
    if (remote.kind !== 'waiting') return;
    if (pollQuery.data) {
      const outcome = pollQuery.data;
      setError(null);
      if (outcome.status !== 'pending') openRequest.current = null;
      if (outcome.status === 'approved' && outcome.token) {
        setRemote({ kind: 'idle' });
        approved.current(outcome.token);
      } else if (outcome.status === 'rejected') {
        setRemote({ kind: 'rejected', by: outcome.decidedBy });
      } else if (outcome.status === 'expired' || outcome.status === 'cancelled') {
        setRemote({ kind: outcome.status });
      } else {
        setRemote({ ...remote, attempt: remote.attempt + 1 });
      }
      return;
    }
    if (pollQuery.isError) {
      const err = pollQuery.error;
      if (claimIsFinal(err)) {
        openRequest.current = null;
        setError(messageOf(err, 'The request can no longer be collected.'));
        setRemote({ kind: 'stopped' });
        return;
      }
      setError(messageOf(err, 'Lost touch with the server; still waiting.'));
      setRemote({ ...remote, attempt: remote.attempt + 1 });
    }
  }, [remote, pollQuery.data, pollQuery.isError, pollQuery.error, pollQuery.dataUpdatedAt, pollQuery.errorUpdatedAt]);

  const cancelOnServer = (id: string) =>
    void callErpFunction('claimPosRemoteApproval', { id, cancel: true }).catch(() => undefined);

  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
      if (openRequest.current) cancelOnServer(openRequest.current);
    };
  }, []);

  const send = async () => {
    setError(null);
    setRemote({ kind: 'sending' });
    try {
      const res = await callErpFunction<Record<string, unknown> | null>(
        'requestPosRemoteApproval',
        {
          ...pettyApprovalTarget(need),
          metadata: {
            ...(registerId ? { register_id: registerId } : {}),
            ...(reason?.trim() ? { reason: reason.trim() } : {}),
          },
        },
      );
      const id = typeof res?.['id'] === 'string' ? res['id'] : '';
      if (!mounted.current) {
        if (id) cancelOnServer(id);
        return;
      }
      if (!id) throw new Error('The request was not recorded. Try again.');
      setRemote({ kind: 'waiting', id, attempt: 0 });
    } catch (err) {
      if (!mounted.current) return;
      setRemote({ kind: 'idle' });
      setError(messageOf(err, 'The request was not sent.'));
    }
  };

  const withdraw = () => {
    if (remote.kind !== 'waiting') return;
    openRequest.current = null;
    cancelOnServer(remote.id);
    setRemote({ kind: 'cancelled' });
  };

  const verify = async (event: FormEvent) => {
    event.preventDefault();
    setBusy(true);
    setError(null);
    try {
      const token = approvalTokenFrom(
        await callErpFunction('verifyEmployeePIN', {
          employee_id: employeeId,
          pin: pin.trim(),
          approver_role_filter: 'approver',
          ...pettyApprovalTarget(need),
        }),
      );
      if (!mounted.current) return;
      if (!token) throw new Error('That PIN did not return an approval. Try again.');
      approved.current(token);
    } catch (err) {
      if (mounted.current) setError(messageOf(err, 'The manager could not approve this.'));
    } finally {
      if (mounted.current) {
        setPin('');
        setBusy(false);
      }
    }
  };

  const waiting = remote.kind === 'waiting' || remote.kind === 'sending';

  return (
    <section
      aria-label="Manager approval"
      className="mb-3 flex flex-col gap-2.5 rounded-[var(--radius)] border border-warn/40 bg-warnbg p-3"
    >
      <div>
        <h3 className={cn(chromeText.sm, 'm-0 font-semibold text-ink')}>
          A manager approves this payout{' '}
          <span className="font-medium tabular-nums">{money(need.amount)}</span>
        </h3>
        <p className={cn(chromeText.xs, 'm-0 text-ink2')}>
          {need.refused
            ? need.message
            : 'Someone who may approve expenses, other than you, approves it; it is then recorded.'}
        </p>
      </div>
      <Segments
        label="How the manager approves"
        options={MODES}
        value={mode}
        onChange={(next) => {
          if (waiting) return;
          setMode(next);
          setError(null);
        }}
      />
      {error && <Notice size="xs">{error}</Notice>}

      {mode === 'remote' && (
        <div className="flex flex-wrap items-center gap-2">
          <p className={cn(chromeText.sm, 'm-0 flex-1 text-ink2')} aria-live="polite">
            {remote.kind === 'waiting'
              ? 'Waiting for a manager. They approve it in Point of sale → Till approvals, within 10 minutes.'
              : remote.kind === 'rejected'
                ? `${remote.by || 'The manager'} turned it down.`
                : remote.kind === 'expired'
                  ? 'Nobody answered within 10 minutes.'
                  : remote.kind === 'cancelled'
                    ? 'Request withdrawn.'
                    : remote.kind === 'stopped'
                      ? 'This request can no longer be collected.'
                      : 'Send it to the managers on duty; this form waits for the answer.'}
          </p>
          {remote.kind === 'waiting' ? (
            <Btn size="sm" variant="quiet" onClick={withdraw}>
              Withdraw
            </Btn>
          ) : (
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
          )}
        </div>
      )}

      {mode === 'pin' && (
        <form className="flex flex-col gap-2" onSubmit={(e) => void verify(e)}>
          <Field label="Manager">
            <RefPicker
              entity="Employee"
              name="petty-approval-manager"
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
              className={INPUT_CLS}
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
