import { useEffect, useId, useRef, useState } from 'react';
import {
  Btn,
  Chip,
  chromeText,
  cn,
  Field,
  INPUT_CLS,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { pickRecordLabel } from '@erp/kit/entity';
import { ErpFormError } from '@erp/components/ErpFormError';
import { Sheet } from '@erp/components/Sheet';
import {
  generatePairingCode,
  pairingStatus,
  revokePairingCode,
  type PairingCode,
} from '../lib/posApi';
import { useRegisters } from '../lib/usePos';
import { errorText } from '../lib/errors';
import { useFieldErrors } from './focusHelpers';

const POLL_MS = 3000;

/** Generates a one-time code a terminal types to pair with a register, and watches for the claim. */
export function PairSheet({
  onClose,
  onPaired,
}: {
  readonly onClose: () => void;
  readonly onPaired: () => void;
}) {
  const toast = useToast();
  const registers = useRegisters();
  const rows = registers.data?.items ?? [];
  const [registerId, setRegisterId] = useState('');
  const autoPicked = useRef(false);
  const [label, setLabel] = useState('');
  const [link, setLink] = useState<PairingCode | null>(null);
  const [left, setLeft] = useState(0);
  const [status, setStatus] = useState('pending');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const fields = useFieldErrors<'register'>();
  const formId = useId();

  useEffect(() => {
    if (autoPicked.current || registerId !== '') return;
    if (rows.length === 1 && typeof rows[0]?.id === 'string') {
      autoPicked.current = true;
      setRegisterId(rows[0].id);
    }
  }, [registerId, rows]);

  useEffect(() => {
    if (!link) return;
    const started = Date.now();
    const controller = new AbortController();
    // Once the code is claimed or has run out there is nothing left to ask about.
    const poll = window.setInterval(() => {
      pairingStatus(link.linkId, controller.signal).then(
        (next) => {
          setStatus(next);
          if (next !== 'pending') window.clearInterval(poll);
          if (next === 'claimed') onPaired();
        },
        () => undefined,
      );
    }, POLL_MS);
    const tick = window.setInterval(() => {
      const remaining = Math.max(
        0,
        link.expiresInSeconds - Math.floor((Date.now() - started) / 1000),
      );
      setLeft(remaining);
      if (remaining === 0) window.clearInterval(poll);
    }, 1000);
    return () => {
      window.clearInterval(tick);
      window.clearInterval(poll);
      controller.abort();
    };
  }, [link, onPaired]);

  const live = link !== null && status === 'pending' && left > 0;

  const generate = async () => {
    if (!registerId) {
      return fields.fail('register', 'Choose the register this terminal rings on.');
    }
    fields.clear();
    setBusy(true);
    setError(null);
    try {
      const register = rows.find((r) => r.id === registerId);
      const next = await generatePairingCode({
        registerId,
        registerName: register ? pickRecordLabel(register) : '',
        label,
      });
      setLink(next);
      setLeft(next.expiresInSeconds);
      setStatus('pending');
    } catch (err) {
      setError(errorText(err, 'No pairing code was generated.'));
    } finally {
      setBusy(false);
    }
  };

  const revoke = async () => {
    if (!link) return;
    setBusy(true);
    try {
      await revokePairingCode(link.linkId);
      setStatus('revoked');
      toast.push('Pairing code revoked', 'success');
    } catch (err) {
      setError(errorText(err, 'The code was not revoked.'));
    } finally {
      setBusy(false);
    }
  };

  const outcome =
    status === 'claimed'
      ? { tone: 'good' as const, text: 'Paired. The terminal is ready for cashier sign-in.' }
      : status === 'revoked'
        ? { tone: 'bad' as const, text: 'Revoked. The code no longer works.' }
        : link && left === 0
          ? { tone: 'warn' as const, text: 'Expired. Generate a new code.' }
          : null;

  return (
    <Sheet
      open
      onClose={busy ? () => undefined : onClose}
      title="Pair a terminal"
      subtitle="A one-time code the terminal enters on its pairing screen"
      footer={
        <>
          <Btn variant="quiet" onClick={onClose} disabled={busy}>
            Close
          </Btn>
          {live ? (
            <Btn variant="danger" onClick={() => void revoke()} loading={busy}>
              Revoke code
            </Btn>
          ) : (
            <Btn variant="primary" type="submit" form={formId} loading={busy}>
              {busy ? 'Working…' : link ? 'New code' : 'Generate code'}
            </Btn>
          )}
        </>
      }
    >
      <form
        ref={fields.formRef}
        id={formId}
        noValidate
        className="flex flex-col gap-3"
        onSubmit={(event) => {
          event.preventDefault();
          if (!busy && !live) void generate();
        }}
      >
        {(error ?? registers.error) && <ErpFormError>{error ?? registers.error}</ErpFormError>}
        <Field label="Register" required error={fields.errorOf('register')}>
          <select
            className={INPUT_CLS}
            value={registerId}
            disabled={live}
            onChange={(e) => setRegisterId(e.target.value)}
          >
            <option value="">Choose…</option>
            {rows.map((r) => (
              <option key={String(r.id)} value={String(r.id)}>
                {pickRecordLabel(r)}
              </option>
            ))}
          </select>
        </Field>
        <Field label="Terminal name" hint="Shown in the device list, e.g. Front counter iPad.">
          <TextInput
            value={label}
            disabled={live}
            autoComplete="off"
            onChange={(e) => setLabel(e.target.value)}
          />
        </Field>
        {link && (
          <div className="flex flex-col items-center gap-2 rounded-[var(--radius)] border border-edge bg-panel2 px-4 py-5">
            <p className={cn(chromeText.xs, 'text-ink3')}>Pairing code</p>
            <p
              aria-live="polite"
              className={cn(
                'font-mono text-[length:var(--fs-xl)] font-semibold tracking-[0.3em] tabular-nums',
                live ? 'text-ink' : 'text-ink3 line-through',
              )}
            >
              {link.code}
            </p>
            {live && (
              <p className={cn(chromeText.xs, 'text-ink3 tabular-nums')}>
                Expires in {Math.floor(left / 60)}:{String(left % 60).padStart(2, '0')}
              </p>
            )}
            {outcome && (
              <Chip tone={outcome.tone} icon={null}>
                {outcome.text}
              </Chip>
            )}
          </div>
        )}
      </form>
    </Sheet>
  );
}
