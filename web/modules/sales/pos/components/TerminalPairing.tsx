import { useState, type FormEvent } from 'react';
import { CheckCircle2Icon, Link2Icon } from 'lucide-react';
import { Btn, Field, TextInput } from '@linearbits/sdk/ui';
import { errorText } from '../lib/errors';
import { claimPairingCode, type PairedTerminal } from '../lib/terminalAuth';

function codeFromLink(): string {
  if (typeof window === 'undefined') return '';
  const params = new URLSearchParams(window.location.search);
  return params.get('code') ?? params.get('token') ?? '';
}

/** The first start of a shop device: the one-time code ties it to a register. */
export function TerminalPairing({
  onPaired,
}: {
  readonly onPaired: (terminal: PairedTerminal) => void;
}) {
  const [code, setCode] = useState(codeFromLink);
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<string | null>(null);

  const claim = async (e: FormEvent) => {
    e.preventDefault();
    if (busy || !code.trim()) return;
    setBusy(true);
    setProblem(null);
    try {
      onPaired(await claimPairingCode(code));
    } catch (err) {
      setProblem(errorText(err, 'That code is wrong or has expired.'));
      setBusy(false);
    }
  };

  return (
    <section className="m-auto w-full max-w-md space-y-5 p-6">
      <header className="space-y-2">
        <Link2Icon className="size-7 text-[var(--eh-ink)]" aria-hidden="true" />
        <h1 className="text-xl font-semibold text-ink">Pair this device with a register</h1>
        <p className="text-sm text-ink3">
          A manager gets the code in the back office, under{' '}
          <strong className="font-medium text-ink2">Point of sale → Device pairing</strong>. It
          works once, for a few minutes.
        </p>
      </header>
      <form onSubmit={(e) => void claim(e)} className="space-y-4">
        <Field label="Pairing code" error={problem ?? undefined} required>
          <TextInput
            id="pos-pairing-code"
            name="pairing_code"
            value={code}
            onChange={(e) => {
              setCode(e.target.value);
              setProblem(null);
            }}
            placeholder="1234 5678"
            className="min-h-12 font-mono text-lg tracking-widest"
            autoComplete="off"
            autoFocus
            required
          />
        </Field>
        <Btn
          type="submit"
          variant="primary"
          className="min-h-12 w-full"
          loading={busy}
          disabled={busy || !code.trim()}
          icon={<CheckCircle2Icon className="size-4" />}
        >
          {busy ? 'Pairing…' : 'Pair this device'}
        </Btn>
      </form>
    </section>
  );
}
