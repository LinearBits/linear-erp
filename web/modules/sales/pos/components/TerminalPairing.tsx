import { useCallback, useEffect, useRef, useState, type FormEvent } from 'react';
import {
  CameraIcon,
  CheckCircle2Icon,
  ClipboardPasteIcon,
  ImageIcon,
  Link2Icon,
  NfcIcon,
  ShieldCheckIcon,
  ShoppingCartIcon,
} from 'lucide-react';
import { Btn, chromeText, cn, Field, INPUT_CLS, Tabs, TextInput } from '@linearbits/sdk/ui';
import { pickRecordLabel } from '@erp/kit/entity';
import { erpModulePath } from '@erp/erpPaths';
import { useErpCan } from '@erp/hooks/useErpSession';
import { errorText } from '../lib/errors';
import { bindDeviceDirectly } from '../lib/posDeviceApi';
import { isWebNfcSupported, parsePairingInput, readNfcTagOnce } from '../lib/posScanInput';
import {
  claimPairingCode,
  terminalFingerprint,
  verifyTerminal,
  type PairedTerminal,
} from '../lib/terminalAuth';
import { useRegisters } from '../lib/usePos';
import {
  isCameraScannerSupported,
  isQrImageSupported,
  QrCodeScannerSheet,
  readQrImage,
} from './QrCodeScannerSheet';

function codeFromLink(): string {
  if (typeof window === 'undefined') return '';
  const params = new URLSearchParams(window.location.search);
  return (
    new URLSearchParams(window.location.hash.slice(1)).get('pair') ??
    params.get('code') ??
    params.get('token') ??
    ''
  );
}

function AdminDirectBind({ onBound }: { readonly onBound: (terminal: PairedTerminal) => void }) {
  const registers = useRegisters();
  const rows = registers.data?.items ?? [];
  const [registerId, setRegisterId] = useState('');
  const [label, setLabel] = useState('');
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<string | null>(null);

  useEffect(() => {
    if (!registerId && rows.length === 1 && typeof rows[0]?.id === 'string') {
      setRegisterId(rows[0].id);
    }
  }, [registerId, rows]);

  const handleBind = async (e: FormEvent) => {
    e.preventDefault();
    if (busy || !registerId) return;
    setBusy(true);
    setProblem(null);
    try {
      await bindDeviceDirectly({
        registerId,
        label,
        fingerprint: terminalFingerprint(),
      });
      const verified = await verifyTerminal();
      if (!verified) throw new Error('The device was bound but could not be verified.');
      onBound(verified);
    } catch (err) {
      setProblem(errorText(err, 'Could not bind this device directly.'));
      setBusy(false);
    }
  };

  return (
    <form onSubmit={(e) => void handleBind(e)} className="space-y-3">
      <p className={cn(chromeText.xs, 'text-ink3')}>
        Bind this browser directly with your signed-in admin account — no one-time code needed.
      </p>
      <Field label="Register" required error={problem ?? undefined}>
        <select
          className={INPUT_CLS}
          value={registerId}
          onChange={(e) => setRegisterId(e.target.value)}
          required
        >
          <option value="">Choose a register…</option>
          {rows.map((r) => (
            <option key={String(r.id)} value={String(r.id)}>
              {pickRecordLabel(r)}
            </option>
          ))}
        </select>
      </Field>
      <Field label="Terminal name" hint="Optional label shown in Device pairing.">
        <TextInput
          value={label}
          placeholder="e.g. Front counter iPad"
          autoComplete="off"
          onChange={(e) => setLabel(e.target.value)}
        />
      </Field>
      <Btn
        type="submit"
        variant="primary"
        className="min-h-11 w-full"
        loading={busy}
        disabled={busy || !registerId}
        icon={<ShieldCheckIcon className="size-4" />}
      >
        {busy ? 'Binding…' : 'Bind this device'}
      </Btn>
    </form>
  );
}

/**
 * First start of a shop device: pair by 8-digit code, pasted link, QR camera
 * scan, NFC tap, or direct admin sign-in bind.
 */
export function TerminalPairing({
  onPaired,
}: {
  readonly onPaired: (terminal: PairedTerminal) => void;
}) {
  const can = useErpCan();
  const canAdminBind = can('pos:manage');
  const [tab, setTab] = useState<'code' | 'admin'>('code');
  const [code, setCode] = useState(codeFromLink);
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<string | null>(null);
  const [scanningQr, setScanningQr] = useState(false);
  const [listeningNfc, setListeningNfc] = useState(false);
  const nfcAbortRef = useRef<AbortController | null>(null);
  const imageInput = useRef<HTMLInputElement>(null);
  const claiming = useRef(false);
  const [reading, setReading] = useState(false);
  const cameraReady = isCameraScannerSupported();
  const nfcReady = isWebNfcSupported();
  const blocked = busy || reading || listeningNfc;

  useEffect(() => () => nfcAbortRef.current?.abort(), []);
  useEffect(() => {
    const url = new URL(window.location.href);
    const fragment = new URLSearchParams(url.hash.slice(1));
    if (!fragment.has('pair') && !url.searchParams.has('token') && !url.searchParams.has('code'))
      return;
    url.searchParams.delete('token');
    url.searchParams.delete('code');
    if (fragment.has('pair')) {
      fragment.delete('pair');
      url.hash = fragment.toString();
    }
    window.history.replaceState(window.history.state, '', url);
  }, []);

  async function readInput(file?: File) {
    setReading(true);
    setProblem(null);
    try {
      const raw = file ? await readQrImage(file) : await navigator.clipboard.readText();
      const token = parsePairingInput(raw);
      if (!/^(?:\d{8}|[a-f0-9]{64})$/i.test(token)) {
        setProblem('Use an 8-digit pairing code or a one-time QR link from Device pairing.');
        return;
      }
      setCode(token);
    } catch {
      setProblem(
        file
          ? 'Choose an image up to 10 MB with one pairing QR code, or type the code.'
          : 'Clipboard access failed. Paste the code or link into the field.',
      );
    } finally {
      setReading(false);
    }
  }

  const submitToken = useCallback(
    async (raw: string) => {
      const token = parsePairingInput(raw);
      if (claiming.current || !token) return;
      claiming.current = true;
      setBusy(true);
      setProblem(null);
      try {
        onPaired(await claimPairingCode(token));
      } catch (err) {
        setProblem(errorText(err, 'That code or link is wrong or has expired.'));
        claiming.current = false;
        setBusy(false);
      }
    },
    [onPaired],
  );

  const claim = (e: FormEvent) => {
    e.preventDefault();
    if (blocked) return;
    void submitToken(code);
  };

  const handleNfcTap = async () => {
    if (listeningNfc) {
      nfcAbortRef.current?.abort();
      setListeningNfc(false);
      return;
    }
    const ctrl = new AbortController();
    nfcAbortRef.current = ctrl;
    setListeningNfc(true);
    setProblem(null);
    try {
      const payload = await readNfcTagOnce(ctrl.signal);
      if (ctrl.signal.aborted) return;
      setCode(payload);
      await submitToken(payload);
    } catch (err) {
      if (!ctrl.signal.aborted) {
        setProblem(errorText(err, 'Could not read that NFC tag.'));
      }
    } finally {
      if (nfcAbortRef.current === ctrl) setListeningNfc(false);
    }
  };

  return (
    <section className="m-auto w-full max-w-md space-y-4 rounded-[var(--radius)] border border-border-default bg-surface-100 p-6">
      <header className="space-y-1.5">
        <div className="flex items-center gap-2 text-accent-text">
          <Link2Icon className="size-5" aria-hidden="true" />
          <span className="font-mono text-[12px] tracking-[0.08em] uppercase">
            POS terminal setup
          </span>
        </div>
        <h1 className="text-xl font-semibold text-ink">Pair this device with a register</h1>
        <p className="text-xs text-ink3">
          Enter an 8-digit code, paste a pairing link, scan a QR code, or tap an NFC tag from{' '}
          <strong className="font-medium text-ink2">Point of sale → Device pairing</strong>.
        </p>
      </header>

      {canAdminBind && (
        <Tabs
          unstyled
          aria-label="Pairing mode"
          value={tab}
          onChange={(next) => {
            if (!blocked) setTab(next);
          }}
          className="grid grid-cols-2 gap-1 rounded-[var(--radius)] border border-border-default bg-surface-75 p-0.5"
          items={[
            {
              id: 'code' as const,
              label: 'Code / QR / NFC',
              buttonProps: {
                className: cn(
                  chromeText.xs,
                  'h-8 rounded-[calc(var(--radius)-2px)] font-medium transition-colors',
                  tab === 'code' ? 'bg-surface-200 text-ink shadow-xs' : 'text-ink3 hover:text-ink',
                ),
              },
            },
            {
              id: 'admin' as const,
              label: 'Admin direct bind',
              buttonProps: {
                className: cn(
                  chromeText.xs,
                  'h-8 rounded-[calc(var(--radius)-2px)] font-medium transition-colors',
                  tab === 'admin'
                    ? 'bg-surface-200 text-ink shadow-xs'
                    : 'text-ink3 hover:text-ink',
                ),
              },
            },
          ]}
        />
      )}

      {tab === 'admin' && canAdminBind ? (
        <AdminDirectBind onBound={onPaired} />
      ) : (
        <form onSubmit={claim} className="space-y-3">
          <Field label="Pairing code or link" error={problem ?? undefined} required>
            <TextInput
              id="pos-pairing-code"
              name="pairing_code"
              value={code}
              disabled={blocked}
              onChange={(e) => {
                setCode(e.target.value);
                setProblem(null);
              }}
              placeholder="1234 5678"
              className="min-h-11 font-mono text-base tracking-widest"
              autoComplete="off"
              autoFocus
              required
            />
          </Field>
          <Btn
            type="submit"
            variant="primary"
            className="min-h-11 w-full"
            loading={busy}
            disabled={blocked || !code.trim()}
            icon={<CheckCircle2Icon className="size-4" />}
          >
            {busy ? 'Pairing…' : 'Pair this device'}
          </Btn>
          <div className="grid grid-cols-2 gap-2">
            <Btn
              type="button"
              variant="quiet"
              className="min-h-10"
              disabled={blocked}
              icon={<CameraIcon className="size-3.5" />}
              onClick={() => setScanningQr(true)}
            >
              {cameraReady ? 'Scan QR code' : 'Camera scan'}
            </Btn>
            <Btn
              type="button"
              variant="quiet"
              className="min-h-10"
              disabled={!nfcReady || busy || reading}
              icon={<NfcIcon className="size-3.5" />}
              title={
                nfcReady ? 'Tap an NFC pairing tag' : 'Web NFC requires a supported Android browser'
              }
              onClick={() => void handleNfcTap()}
            >
              {listeningNfc ? 'Cancel NFC' : 'Tap NFC'}
            </Btn>
            {isQrImageSupported() && (
              <>
                <input
                  ref={imageInput}
                  type="file"
                  accept="image/*"
                  hidden
                  aria-label="Pairing QR image"
                  onChange={(event) => {
                    const file = event.currentTarget.files?.[0];
                    event.currentTarget.value = '';
                    if (file) void readInput(file);
                  }}
                />
                <Btn
                  type="button"
                  variant="quiet"
                  className="min-h-10"
                  disabled={blocked}
                  icon={<ImageIcon className="size-3.5" />}
                  onClick={() => imageInput.current?.click()}
                >
                  QR image
                </Btn>
              </>
            )}
            {typeof navigator.clipboard?.readText === 'function' && (
              <Btn
                type="button"
                variant="quiet"
                className="min-h-10"
                disabled={blocked}
                icon={<ClipboardPasteIcon className="size-3.5" />}
                onClick={() => void readInput()}
              >
                Paste code or link
              </Btn>
            )}
          </div>
          {reading && (
            <p role="status" className="text-sm text-ink2">
              Reading pairing details…
            </p>
          )}
        </form>
      )}

      <footer className="flex items-center justify-between border-t border-border-default pt-3">
        <span className={cn(chromeText.xs, 'text-ink3')}>Have a workspace login?</span>
        <a
          href={erpModulePath('pos', 'sell')}
          className={cn(
            chromeText.xs,
            'inline-flex items-center gap-1 font-medium text-accent-text hover:underline',
          )}
        >
          <ShoppingCartIcon className="size-3" aria-hidden="true" />
          Open back-office till
        </a>
      </footer>

      {scanningQr && (
        <QrCodeScannerSheet
          title="Scan pairing QR code"
          hint="Scan the QR code shown in Device pairing"
          onClose={() => setScanningQr(false)}
          onDetected={(raw) => {
            setScanningQr(false);
            setCode(raw);
            void submitToken(raw);
          }}
        />
      )}
    </section>
  );
}
