import { useEffect, useId, useRef, useState } from 'react';
import { HashIcon, NfcIcon, QrCodeIcon } from 'lucide-react';
import {
  Btn,
  Chip,
  chromeText,
  cn,
  DialogShortcutHint,
  Field,
  INPUT_CLS,
  SyntaxClauseChip,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { pickRecordLabel } from '@erp/kit/entity';
import { CopyButton } from '@erp/components/CopyButton';
import { ErpDialog, ErpDialogCancel } from '@erp/components/ErpDialog';
import { ErpFormError } from '@erp/components/ErpFormError';
import { QrSvg } from '@erp/components/QrSvg';
import { ConfirmDialog } from '@erp/components/Sheet';
import { revokePairingCode } from '../lib/posApi';
import {
  formatPairingCode,
  generatePairingLink,
  pairingAbsoluteUrl,
  type PairingLink,
  type PairingMethod,
} from '../lib/posDeviceApi';
import { isWebNfcSupported, writeNfcTag } from '../lib/posScanInput';
import { useRegisters } from '../lib/usePos';
import { errorText } from '../lib/errors';
import { useFieldErrors } from './focusHelpers';

const POLL_MS = 3000;

const METHODS: readonly {
  readonly id: PairingMethod;
  readonly label: string;
  readonly icon: typeof HashIcon;
}[] = [
  { id: 'numeric', label: 'Numeric code', icon: HashIcon },
  { id: 'qr', label: 'QR code', icon: QrCodeIcon },
  { id: 'nfc', label: 'Tap card', icon: NfcIcon },
];

function watchPairingLink(
  link: { readonly linkId: string; readonly expiresInSeconds: number },
  onStatus: (status: 'claimed' | 'expired' | 'unknown') => void,
  onLeft: (left: number) => void,
  onPaired: () => void,
): () => void {
  const started = Date.now();
  const controller = new AbortController();
  let active = true;
  let checking = false;
  const poll = window.setInterval(() => {
    if (checking) return;
    checking = true;
    import('../lib/posApi')
      .then(({ pairingStatus }) => pairingStatus(link.linkId, controller.signal))
      .then(
        (next) => {
          if (!active) return;
          checking = false;
          if (next === 'pending') return;
          onStatus(next === 'claimed' || next === 'expired' ? next : 'unknown');
          window.clearInterval(poll);
          if (next === 'claimed') onPaired();
        },
        () => {
          checking = false;
        },
      );
  }, POLL_MS);
  const tick = window.setInterval(() => {
    const remaining = Math.max(
      0,
      link.expiresInSeconds - Math.floor((Date.now() - started) / 1000),
    );
    onLeft(remaining);
    if (remaining === 0) window.clearInterval(poll);
  }, 1000);
  return () => {
    active = false;
    window.clearInterval(tick);
    window.clearInterval(poll);
    controller.abort();
  };
}

/**
 * Generates a one-time pairing credential (8-digit code, scannable QR link,
 * or NFC payload) to bind a terminal to a register, and watches for the claim.
 */
export function PairSheet({
  initialRegisterId = '',
  onClose,
  onPaired,
}: {
  readonly initialRegisterId?: string;
  readonly onClose: () => void;
  readonly onPaired: () => void;
}) {
  const toast = useToast();
  const registers = useRegisters();
  const rows = registers.data?.items ?? [];
  const [registerId, setRegisterId] = useState(initialRegisterId);
  const submitting = useRef(false);
  const registerError = registers.lastError ?? registers.error;
  const autoPicked = useRef(false);
  const [label, setLabel] = useState('');
  const [method, setMethod] = useState<PairingMethod>('numeric');
  const [link, setLink] = useState<PairingLink | null>(null);
  const [left, setLeft] = useState(0);
  const [status, setStatus] = useState('pending');
  const [busy, setBusy] = useState(false);
  const revokingRef = useRef(false);
  const [confirmRevoke, setConfirmRevoke] = useState(false);
  const [writingNfc, setWritingNfc] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const fields = useFieldErrors<'register'>();
  const formId = useId();
  const nfcSupported = isWebNfcSupported();

  useEffect(() => {
    if (autoPicked.current || registerId !== '') return;
    if (rows.length === 1 && typeof rows[0]?.id === 'string') {
      autoPicked.current = true;
      setRegisterId(rows[0].id);
    }
  }, [registerId, rows]);

  useEffect(() => {
    if (!link || status !== 'pending') return undefined;
    return watchPairingLink(link, setStatus, setLeft, onPaired);
  }, [link, onPaired, status]);

  const live = link !== null && status === 'pending' && left > 0;
  const pct =
    link && link.expiresInSeconds > 0 ? Math.min(100, (left / link.expiresInSeconds) * 100) : 0;

  const generate = async () => {
    if (submitting.current || registers.loading || registerError) return;
    const register = rows.find((r) => r.id === registerId);
    if (!register) {
      return fields.fail('register', 'Choose the register this terminal rings on.');
    }
    submitting.current = true;
    fields.clear();
    setBusy(true);
    setError(null);
    try {
      const next = await generatePairingLink({
        registerId,
        registerName: pickRecordLabel(register),
        label,
        method,
      });
      setLink(next);
      setLeft(next.expiresInSeconds);
      setStatus('pending');
    } catch (err) {
      setError(errorText(err, 'No pairing code was generated.'));
    } finally {
      submitting.current = false;
      setBusy(false);
    }
  };

  const revoke = async () => {
    if (!link || revokingRef.current) return;
    revokingRef.current = true;
    setBusy(true);
    try {
      await revokePairingCode(link.linkId);
      setStatus('revoked');
      setConfirmRevoke(false);
      toast.push('Pairing credential revoked', 'success');
    } catch (err) {
      setConfirmRevoke(false);
      setError(errorText(err, 'The code was not revoked.'));
    } finally {
      revokingRef.current = false;
      setBusy(false);
    }
  };

  const handleWriteNfc = async () => {
    if (!link?.nfcPayload || writingNfc) return;
    setWritingNfc(true);
    try {
      await writeNfcTag(link.nfcPayload);
      toast.push('Tap card written. Tap it on the terminal to pair.', 'success');
    } catch (err) {
      toast.push(
        errorText(err, 'Could not write the tap card. Hold it against this device and try again.'),
        'error',
      );
    } finally {
      setWritingNfc(false);
    }
  };

  const outcome =
    status === 'claimed'
      ? { tone: 'good' as const, text: 'Paired. The terminal is ready for cashier sign-in.' }
      : status === 'revoked'
        ? { tone: 'bad' as const, text: 'Revoked. The credential no longer works.' }
        : status === 'unknown'
          ? {
              tone: 'warn' as const,
              text: 'This credential is no longer available. Generate a new one.',
            }
          : status === 'expired' || (link && left === 0)
            ? { tone: 'warn' as const, text: 'Expired. Generate a new one.' }
            : null;

  const qrHref = link ? pairingAbsoluteUrl(link.qrUrl, link.pairingToken) : '';

  return (
    <ErpDialog
      open
      size="medium"
      hue="emerald"
      onClose={onClose}
      dirty={link === null && label.trim() !== ''}
      busy={busy}
      title="Pair a terminal"
      subtitle="Pair with a code, a QR code or a tap card"
      footer={
        <>
          {!live ? <DialogShortcutHint label="to generate" className="me-auto" /> : null}
          <ErpDialogCancel>Close</ErpDialogCancel>
          {live ? (
            <Btn variant="danger" onClick={() => setConfirmRevoke(true)} loading={busy}>
              Revoke
            </Btn>
          ) : (
            <Btn
              variant="primary"
              type="submit"
              form={formId}
              loading={busy}
              disabled={registers.loading || Boolean(registerError)}
            >
              {busy
                ? 'Working…'
                : link
                  ? 'Generate new'
                  : method === 'qr'
                    ? 'Generate QR code'
                    : method === 'nfc'
                      ? 'Set up a tap card'
                      : 'Generate code'}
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
        {(error ?? registerError) && <ErpFormError>{error ?? registerError}</ErpFormError>}

        <div
          role="radiogroup"
          aria-label="Pairing method"
          className="grid grid-cols-3 gap-1 rounded-[var(--radius)] border border-border-default bg-surface-75 p-0.5"
        >
          {METHODS.map(({ id, label: text, icon: Icon }) => {
            const active = method === id;
            return (
              <button
                tabIndex={0}
                key={id}
                type="button"
                role="radio"
                aria-checked={active}
                disabled={live}
                onClick={() => {
                  setMethod(id);
                  setLink(null);
                  setError(null);
                }}
                className={cn(
                  chromeText.xs,
                  'inline-flex h-8 items-center justify-center gap-1.5 rounded-[calc(var(--radius)-2px)] px-2 font-medium transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/70',
                  active ? 'bg-surface-200 text-ink shadow-xs' : 'text-ink3 hover:text-ink',
                  live && 'opacity-60',
                )}
              >
                <Icon aria-hidden="true" className="size-3.5" />
                <span>{text}</span>
              </button>
            );
          })}
        </div>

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
        <Field
          label="Terminal name"
          afterLabel={<SyntaxClauseChip>optional</SyntaxClauseChip>}
          hint="Shown in the device list, e.g. Front counter iPad."
        >
          <TextInput
            placeholder="Front counter"
            value={label}
            disabled={live}
            autoComplete="off"
            onChange={(e) => setLabel(e.target.value)}
          />
        </Field>

        {link && (
          <div className="flex flex-col items-center gap-2.5 overflow-hidden rounded-[var(--radius)] border border-border-default bg-surface-100 p-4">
            {live && link.method === 'numeric' && (
              <>
                <p className="font-mono text-[12px] tracking-[0.08em] text-ink3 uppercase">
                  One-time pairing code
                </p>
                <div className="flex items-center gap-2">
                  <p
                    aria-live="polite"
                    className={cn(
                      'font-mono text-[length:var(--fs-xl)] font-semibold tracking-[0.2em] tabular-nums',
                      live ? 'text-ink' : 'text-ink3 line-through',
                    )}
                  >
                    {formatPairingCode(link.code)}
                  </p>
                  {live && <CopyButton value={link.code} label="Copy pairing code" />}
                </div>
              </>
            )}

            {link.method === 'qr' && live && (
              <>
                <p className="font-mono text-[12px] tracking-[0.08em] text-ink3 uppercase">
                  Scan on the till device
                </p>
                <div className="rounded-[var(--radius)] border border-border-default bg-white p-5">
                  <QrSvg value={qrHref} size={168} level="M" label="Terminal pairing QR code" />
                </div>
                <div className="flex w-full min-w-0 items-center gap-1 rounded-[var(--radius)] border border-border-default bg-surface-75 px-2 py-1">
                  <span className="min-w-0 flex-1 text-xs text-ink3">One-time pairing link</span>
                  <CopyButton value={qrHref} label="Copy pairing link" />
                </div>
              </>
            )}

            {live && link.method === 'nfc' && (
              <>
                <p className="font-mono text-[12px] tracking-[0.08em] text-ink3 uppercase">
                  Text for the tap card
                </p>
                <div className="flex w-full min-w-0 items-center gap-1 rounded-[var(--radius)] border border-border-default bg-surface-75 px-2.5 py-2">
                  <code
                    className={cn(
                      'min-w-0 flex-1 truncate font-mono text-xs',
                      live ? 'text-ink' : 'text-ink3 line-through',
                    )}
                  >
                    {link.nfcPayload}
                  </code>
                  {live && <CopyButton value={link.nfcPayload} label="Copy the tap card text" />}
                </div>
                {live && nfcSupported && (
                  <Btn
                    size="sm"
                    variant="quiet"
                    loading={writingNfc}
                    icon={<NfcIcon className="size-3.5" />}
                    onClick={() => void handleWriteNfc()}
                  >
                    Write to the tap card
                  </Btn>
                )}
              </>
            )}

            {live && (
              <div className="w-full space-y-1">
                <div className="h-1 w-full overflow-hidden rounded-full bg-surface-200">
                  <div
                    className="h-full bg-accent transition-[width] duration-1000 linear"
                    style={{ width: `${pct}%` }}
                  />
                </div>
                <p className={cn(chromeText.xs, 'text-center text-ink3 tabular-nums')}>
                  Expires in {Math.floor(left / 60)}:{String(left % 60).padStart(2, '0')}
                </p>
              </div>
            )}
            {outcome && (
              <Chip tone={outcome.tone} icon={null}>
                {outcome.text}
              </Chip>
            )}
          </div>
        )}
      </form>
      <ConfirmDialog
        open={confirmRevoke && live}
        title="Revoke this pairing credential?"
        body="Any terminal that has not claimed it yet will no longer be able to pair with this code."
        confirmLabel="Revoke"
        tone="danger"
        busy={busy}
        onClose={() => {
          if (!revokingRef.current) setConfirmRevoke(false);
        }}
        onConfirm={() => void revoke()}
      />
    </ErpDialog>
  );
}
