import { useEffect, useState, type FormEvent } from 'react';
import { SaveIcon, ShieldIcon } from 'lucide-react';
import { Btn, chromeText, cn, Field, INPUT_CLS, TextInput, useToast } from '@linearbits/sdk/ui';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpSection } from '@erp/components/PageKit';
import { errorText } from '../lib/errors';
import {
  fetchPosSecurityPolicy,
  updatePosSecurityPolicy,
  type PairingMode,
} from '../lib/posDeviceApi';

/**
 * Supabase-Studio-style security policy panel for POS device pairing and
 * network rules (`GET/PUT /api/v1/pos/tenant-security`).
 */
export function PosSecurityPanel({ canManage }: { readonly canManage: boolean }) {
  const toast = useToast();
  const policy = useErpResource('pos:tenant-security', fetchPosSecurityPolicy);
  const [pairingMode, setPairingMode] = useState<PairingMode>('both');
  const [ttlDays, setTtlDays] = useState('30');
  const [cidrsText, setCidrsText] = useState('');
  const [fingerprintRequired, setFingerprintRequired] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!policy.data) return;
    setPairingMode(policy.data.pairingMode);
    setTtlDays(String(policy.data.deviceTtlDays));
    setCidrsText(policy.data.allowedCidrs.join('\n'));
    setFingerprintRequired(policy.data.fingerprintRequired);
  }, [policy.data]);

  const save = async (e: FormEvent) => {
    e.preventDefault();
    if (!canManage || busy) return;
    setBusy(true);
    setError(null);
    const parsedTtl = Math.max(1, Math.min(365, Math.round(Number(ttlDays) || 30)));
    const allowedCidrs = cidrsText
      .split(/[\n,]+/)
      .map((s) => s.trim())
      .filter(Boolean);
    try {
      await updatePosSecurityPolicy({
        pairingMode,
        deviceTtlDays: parsedTtl,
        allowedCidrs,
        fingerprintRequired,
      });
      toast.push('Terminal security policy saved', 'success');
      policy.reload();
    } catch (err) {
      setError(errorText(err, 'Could not save terminal security policy.'));
    } finally {
      setBusy(false);
    }
  };

  return (
    <ErpSection
      id="pos-security-policy"
      title="Terminal security policy"
      icon={ShieldIcon}
      collapsible
      defaultOpen={false}
    >
      <form onSubmit={(e) => void save(e)} className="grid gap-3 p-3 sm:grid-cols-2 lg:grid-cols-3">
        {(error ?? policy.error) && (
          <div className="sm:col-span-2 lg:col-span-3">
            <ErpFormError>{error ?? policy.error}</ErpFormError>
          </div>
        )}
        <Field label="Pairing mode" hint="Controls how new browsers bind to registers.">
          <select
            className={INPUT_CLS}
            value={pairingMode}
            disabled={!canManage || policy.loading}
            onChange={(e) => setPairingMode(e.target.value as PairingMode)}
          >
            <option value="both">Codes, QR, NFC, and admin direct bind</option>
            <option value="code_only">One-time code / QR / NFC only</option>
            <option value="admin_only">Admin direct bind only</option>
          </select>
        </Field>
        <Field label="Device trust lifetime (days)" hint="1 to 365 days before re-pairing.">
          <TextInput
            type="number"
            min={1}
            max={365}
            value={ttlDays}
            disabled={!canManage || policy.loading}
            onChange={(e) => setTtlDays(e.target.value)}
            className="tabular-nums"
          />
        </Field>
        <Field label="Hardware binding" hint="Lock each device cookie to its browser profile.">
          <label className="flex h-8 cursor-pointer items-center gap-2 rounded-[var(--radius)] border border-border-default bg-surface-75 px-2.5">
            <input
              type="checkbox"
              checked={fingerprintRequired}
              disabled={!canManage || policy.loading}
              onChange={(e) => setFingerprintRequired(e.target.checked)}
              className="size-3.5 accent-[var(--accent)]"
            />
            <span className={cn(chromeText.xs, 'text-ink')}>Require device fingerprint</span>
          </label>
        </Field>
        <div className="sm:col-span-2 lg:col-span-3">
          <Field
            label="Allowed IP addresses / CIDRs"
            hint="Optional. One IP or CIDR per line (e.g. 192.168.1.0/24). Leave blank to allow any network."
          >
            <textarea
              rows={2}
              value={cidrsText}
              disabled={!canManage || policy.loading}
              onChange={(e) => setCidrsText(e.target.value)}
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
              Save security policy
            </Btn>
          </div>
        )}
      </form>
    </ErpSection>
  );
}
