import { useEffect, useState, type FormEvent } from 'react';
import { SaveIcon, ShieldIcon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  Field,
  INPUT_CLS,
  Skeleton,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpSection } from '@erp/components/PageKit';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { errorText } from '../lib/errors';
import {
  fetchPosSecurityPolicy,
  updatePosSecurityPolicy,
  type PairingMode,
  type PosSecurityPolicy,
} from '../lib/posDeviceApi';

interface Draft {
  readonly pairingMode: PairingMode;
  readonly ttlDays: string;
  readonly cidrsText: string;
  readonly fingerprintRequired: boolean;
}

const draftOf = (policy: PosSecurityPolicy): Draft => ({
  pairingMode: policy.pairingMode,
  ttlDays: String(policy.deviceTtlDays),
  cidrsText: policy.allowedCidrs.join('\n'),
  fingerprintRequired: policy.fingerprintRequired,
});

const sameDraft = (a: Draft, b: Draft) =>
  a.pairingMode === b.pairingMode &&
  a.ttlDays === b.ttlDays &&
  a.cidrsText === b.cidrsText &&
  a.fingerprintRequired === b.fingerprintRequired;

/**
 * Which browsers may become a till, for how long, and from which networks
 * (`GET/PUT /api/v1/pos/tenant-security`).
 */
export function PosSecurityPanel({ canManage }: { readonly canManage: boolean }) {
  const toast = useToast();
  const policy = useErpResource('pos:tenant-security', fetchPosSecurityPolicy);
  /** What the viewer changed; null shows what is saved. */
  const [draft, setDraft] = useState<Draft | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const saved = policy.data ? draftOf(policy.data) : null;
  const dirty = draft !== null && saved !== null && !sameDraft(draft, saved);
  const shown = draft ?? saved;
  useUnsavedChanges(dirty);

  useEffect(() => {
    if (draft && !dirty) setDraft(null);
  }, [draft, dirty]);

  const set = (change: Partial<Draft>) => {
    if (shown) setDraft({ ...shown, ...change });
  };

  const save = async (e: FormEvent) => {
    e.preventDefault();
    if (!canManage || busy || !shown) return;
    const rawTtl = shown.ttlDays.trim();
    const parsedTtl = Number(rawTtl);
    if (!rawTtl || !Number.isInteger(parsedTtl) || parsedTtl < 1 || parsedTtl > 3650) {
      setError('Enter a whole number of days from 1 to 3650.');
      return;
    }
    const cidrs = shown.cidrsText
      .split(/[\n,]+/)
      .map((s) => s.trim())
      .filter(Boolean);
    const badCidr = cidrs.find((entry) => !/^[^/\s]+\/\d{1,3}$/.test(entry));
    if (badCidr) {
      setError(
        `Invalid network "${badCidr}". Use CIDR notation with a mask, such as 192.168.1.0/24 or 192.168.1.10/32.`,
      );
      return;
    }
    setBusy(true);
    setError(null);
    const next: PosSecurityPolicy = {
      pairingMode: shown.pairingMode,
      deviceTtlDays: parsedTtl,
      allowedCidrs: cidrs,
      fingerprintRequired: shown.fingerprintRequired,
    };
    try {
      const savedPolicy = await updatePosSecurityPolicy(next);
      setDraft(draftOf(savedPolicy));
      toast.push('Till security rules saved', 'success');
      policy.reload();
    } catch (err) {
      setError(errorText(err, 'Could not save the till security rules.'));
    } finally {
      setBusy(false);
    }
  };

  return (
    <ErpSection
      id="pos-security-policy"
      title="Till security"
      icon={ShieldIcon}
      collapsible
      defaultCollapsed
    >
      {policy.error && !policy.data ? (
        <LoadFailed
          className="m-3"
          what="the till security rules"
          error={policy.error}
          onRetry={policy.reload}
        />
      ) : !shown ? (
        <div className="p-3">
          <Skeleton className="h-24 w-full" ariaLabel="Loading the till security rules" />
        </div>
      ) : (
        <form
          onSubmit={(e) => void save(e)}
          className="grid gap-3 p-3 sm:grid-cols-2 lg:grid-cols-3"
        >
          {error && (
            <div className="sm:col-span-2 lg:col-span-3">
              <ErpFormError>{error}</ErpFormError>
            </div>
          )}
          <Field label="How a till is paired" hint="Who can turn a new browser into a till.">
            <select
              className={cn(INPUT_CLS, 'erp-select')}
              value={shown.pairingMode}
              disabled={!canManage}
              onChange={(e) => set({ pairingMode: e.target.value as PairingMode })}
            >
              <option value="any">With a code, QR or tap card, or by an admin</option>
              <option value="code_only">Only with a one-time code, QR or tap card</option>
              <option value="admin_only">Only by an admin</option>
            </select>
          </Field>
          <Field label="Pair again after (days)" hint="From 1 to 3650 days.">
            <TextInput
              type="number"
              min={1}
              max={3650}
              value={shown.ttlDays}
              disabled={!canManage}
              onChange={(e) => set({ ttlDays: e.target.value })}
              className="tabular-nums"
            />
          </Field>
          <Field label="Same browser" hint="A copied sign-in stops working in any other browser.">
            <label className="flex h-8 cursor-pointer items-center gap-2 rounded-[var(--radius)] border border-border-default bg-surface-75 px-2.5">
              <input
                type="checkbox"
                checked={shown.fingerprintRequired}
                disabled={!canManage}
                onChange={(e) => set({ fingerprintRequired: e.target.checked })}
                className="size-3.5 accent-[var(--accent)]"
              />
              <span className={cn(chromeText.xs, 'text-ink')}>
                Only the browser that was paired
              </span>
            </label>
          </Field>
          <div className="sm:col-span-2 lg:col-span-3">
            <Field
              label="Allowed networks"
              hint="Optional. One CIDR subnet per line, such as 192.168.1.0/24 or 192.168.1.10/32. Leave empty to allow any network."
            >
              <textarea
                rows={2}
                value={shown.cidrsText}
                disabled={!canManage}
                onChange={(e) => set({ cidrsText: e.target.value })}
                placeholder="192.168.1.0/24"
                className={cn(INPUT_CLS, 'h-auto py-1.5 font-mono text-xs')}
              />
            </Field>
          </div>
          {canManage && (
            <div className="flex items-center justify-end sm:col-span-2 lg:col-span-3">
              <Btn
                type="submit"
                size="sm"
                variant="primary"
                loading={busy}
                icon={<SaveIcon className="size-3.5" />}
              >
                Save till security
              </Btn>
            </div>
          )}
        </form>
      )}
    </ErpSection>
  );
}
