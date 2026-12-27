import { useMemo, useState } from 'react';
import { CheckIcon, FlagIcon, RotateCcwIcon, SaveIcon, XIcon } from 'lucide-react';
import {
  Btn,
  Chip,
  chromeText,
  cn,
  Field,
  INPUT_CLS,
  EmptyState,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import {
  decidePlatformFeatureFlagRevision,
  fetchPlatformFeatureFlagRevisions,
  fetchPlatformTenantSummaries,
  submitPlatformFeatureFlags,
} from './api/platformApi';
import { invalidateErpResources } from './api/useErpResource';
import { manageControl, useErpPlatformCanManage } from './access';
import { usePlatformRead } from './usePlatformRead';
import { usePlatformDraft, type RegisterPlatformDraft } from './usePlatformDraft';
import { PlatformReadNotice } from './PlatformResults';
import { ErpPanel } from './ui';

interface FlagDef {
  readonly name: string;
  readonly label: string;
  readonly description: string;
  readonly category: 'pos' | 'advanced';
  readonly defaultValue: boolean;
  readonly logicKey?: string;
}

const FLAG_DEFS: readonly FlagDef[] = [
  {
    name: 'pos_gift_cards',
    label: 'Gift cards',
    description: 'Sell, check, and redeem gift cards at the till.',
    category: 'pos',
    defaultValue: true,
  },
  {
    name: 'pos_customer_display',
    label: 'Customer display',
    description: 'Show the basket and total on a customer-facing screen.',
    category: 'pos',
    defaultValue: false,
  },
  {
    name: 'pos_discounts',
    label: 'Discounts and promotions',
    description: 'Apply discounts and promotions to sales at the till.',
    category: 'pos',
    defaultValue: true,
  },
  {
    name: 'pos_returns',
    label: 'Returns',
    description: 'Take returns and refunds at the till.',
    category: 'pos',
    defaultValue: true,
  },
  {
    name: 'advanced_promotions',
    label: 'Promotion rules',
    description: 'Apply published promotion rules (promotions.apply) to sales.',
    category: 'advanced',
    defaultValue: true,
    logicKey: 'promotions.apply',
  },
  {
    name: 'logic_engine_pricing',
    label: 'Pricing rules',
    description: 'Price sales with published pricing rules (pricing.resolve).',
    category: 'advanced',
    defaultValue: true,
    logicKey: 'pricing.resolve',
  },
  {
    name: 'pos_loyalty_program',
    label: 'Loyalty rules',
    description:
      'Work out points with the built-in example of the loyalty rule (loyalty.calculate). A rule that a company publishes itself counts without this. Without either, the loyalty program’s own rate and tiers count.',
    category: 'advanced',
    defaultValue: false,
    logicKey: 'loyalty.calculate',
  },
];

const DEFAULTS: Record<string, boolean> = Object.fromEntries(
  FLAG_DEFS.map((f) => [f.name, f.defaultValue]),
);

const isPublished = (status: string) => status === 'published' || status === 'approved';

export function PlatformFeatureFlagsTab({
  onDraftGuard,
}: {
  readonly onDraftGuard?: RegisterPlatformDraft | undefined;
}) {
  const toast = useToast();
  const canManage = useErpPlatformCanManage();
  const [tenantId, setTenantId] = useState('');
  const [search, setSearch] = useState('');
  const [summary, setSummary] = useState('Platform operator feature flag update');
  const [decisionNote, setDecisionNote] = useState('');
  const [overrides, setOverrides] = useState<Record<string, boolean> | null>(null);
  const [busy, setBusy] = useState(false);

  const tenants = usePlatformRead('platform:tenants', fetchPlatformTenantSummaries);
  const revisions = usePlatformRead(`platform:feature-flags:${tenantId || 'default'}`, (signal) =>
    fetchPlatformFeatureFlagRevisions(tenantId || undefined, signal),
  );
  const scopeAvailable = !tenantId || !!tenants.data?.some((tenant) => tenant.id === tenantId);
  const ready = !!revisions.data && scopeAvailable;
  const locked = !ready || busy || revisions.loading;

  const baseline = useMemo(() => {
    const live = revisions.data?.find((r) => isPublished(String(r.status ?? '').toLowerCase()));
    const fromRev = live?.flags ?? live?.payload?.flags ?? {};
    return { ...DEFAULTS, ...fromRev };
  }, [revisions.data]);

  const current = overrides ?? baseline;
  const dirty = useMemo(
    () => FLAG_DEFS.some((f) => Boolean(current[f.name]) !== Boolean(baseline[f.name])),
    [current, baseline],
  );
  const { guard, prompt } = usePlatformDraft(
    canManage && dirty,
    onDraftGuard,
    'Leaving discards your changes to these feature flags.',
  );

  const visibleDefs = useMemo(() => {
    const q = search.trim().toLowerCase();
    if (!q) return FLAG_DEFS;
    return FLAG_DEFS.filter(
      (f) =>
        f.name.toLowerCase().includes(q) ||
        f.label.toLowerCase().includes(q) ||
        f.description.toLowerCase().includes(q),
    );
  }, [search]);

  const handleSubmit = async () => {
    if (!canManage || locked || !dirty) return;
    setBusy(true);
    try {
      await submitPlatformFeatureFlags(
        current,
        summary.trim() || 'Feature flag update',
        tenantId || undefined,
      );
      toast.push('Feature flags updated.', 'success');
      setOverrides(null);
      invalidateErpResources('platform:feature-flags:');
    } catch (err) {
      toast.push(err instanceof Error ? err.message : 'Could not save feature flags.', 'error');
    } finally {
      setBusy(false);
    }
  };

  const handleDecide = async (
    revId: string,
    action: 'approve' | 'reject' | 'request-live-restore',
  ) => {
    if (!canManage || locked) return;
    setBusy(true);
    try {
      await decidePlatformFeatureFlagRevision(
        revId,
        action,
        tenantId || undefined,
        action === 'reject'
          ? decisionNote.trim() || 'Rejected by platform operator'
          : decisionNote.trim() || undefined,
      );
      setDecisionNote('');
      toast.push(`Revision ${action.replace(/-/g, ' ')} succeeded.`, 'success');
      invalidateErpResources('platform:feature-flags:');
    } catch (err) {
      toast.push(err instanceof Error ? err.message : 'Revision action failed.', 'error');
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="grid gap-4 lg:grid-cols-[minmax(0,3fr)_minmax(0,2fr)]">
      <ErpPanel
        title="Feature flags"
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <select
              aria-label="Target tenant"
              disabled={busy}
              className={cn(INPUT_CLS, 'h-8 w-48')}
              value={tenantId}
              onChange={(event) => {
                const next = event.target.value;
                if (next === tenantId) return;
                guard(() => {
                  setTenantId(next);
                  setDecisionNote('');
                  setSummary('Platform operator feature flag update');
                  setOverrides(null);
                });
              }}
            >
              <option value="">Platform defaults</option>
              {!scopeAvailable && (
                <option value={tenantId} disabled>
                  Tenant unavailable
                </option>
              )}
              {(tenants.data ?? []).map((t) => (
                <option key={t.id} value={t.id}>
                  {t.name}
                </option>
              ))}
            </select>
            <TextInput
              type="search"
              aria-label="Filter flags"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder="Filter flags…"
              className="h-8 w-40"
            />
          </div>
        }
      >
        {tenants.error && <PlatformReadNotice read={tenants} label="target tenants" />}
        <PlatformReadNotice read={revisions} label="feature flags" />
        {!scopeAvailable && !tenants.error && (
          <p role="status" className="p-4 text-sm text-ink2">
            Choose an available tenant to view its flags.
          </p>
        )}
        {ready && (
          <>
            {!visibleDefs.length && (
              <EmptyState
                icon={<FlagIcon />}
                title="No matching feature flags"
                action={
                  <Btn size="sm" variant="quiet" onClick={() => setSearch('')}>
                    Clear search
                  </Btn>
                }
              />
            )}
            <ul className="divide-y divide-edge">
              {visibleDefs.map((flag) => {
                const on = Boolean(current[flag.name]);
                return (
                  <li key={flag.name} className="flex items-center justify-between gap-3 px-4 py-3">
                    <div className="min-w-0">
                      <div className="flex flex-wrap items-center gap-1.5">
                        <span className={cn(chromeText.sm, 'font-medium text-ink')}>
                          {flag.label}
                        </span>
                        <Chip tone={flag.category === 'pos' ? 'default' : 'accent'}>
                          {flag.category}
                        </Chip>
                        {flag.logicKey && (
                          <span className="font-mono text-[12px] text-ink3">{flag.logicKey}</span>
                        )}
                      </div>
                      {on !== Boolean(baseline[flag.name]) && <Chip tone="warn">Changed</Chip>}
                      <p className={cn(chromeText.xs, 'mt-0.5 text-ink2')}>{flag.description}</p>
                    </div>
                    <Btn
                      size="xs"
                      variant={on ? 'primary' : 'quiet'}
                      aria-label={flag.label}
                      aria-pressed={on}
                      {...manageControl(canManage, locked)}
                      onClick={() =>
                        setOverrides((prev) => ({ ...(prev ?? baseline), [flag.name]: !on }))
                      }
                    >
                      {on ? 'Enabled' : 'Disabled'}
                    </Btn>
                  </li>
                );
              })}
            </ul>
            <div className="flex flex-wrap items-end justify-between gap-3 border-t border-edge p-3">
              <div className="min-w-0 flex-1 basis-52">
                <Field label="Change summary" dense>
                  <TextInput
                    value={summary}
                    onChange={(e) => setSummary(e.target.value)}
                    disabled={!canManage || locked}
                  />
                </Field>
              </div>
              <div className="flex gap-2">
                {dirty && (
                  <Btn size="sm" variant="ghost" onClick={() => setOverrides(null)} disabled={busy}>
                    Reset
                  </Btn>
                )}
                <Btn
                  size="sm"
                  variant="primary"
                  {...manageControl(canManage, locked || !dirty)}
                  icon={<SaveIcon className="size-3.5" />}
                  onClick={() => void handleSubmit()}
                >
                  {busy ? 'Saving…' : 'Save flags'}
                </Btn>
              </div>
            </div>
          </>
        )}
      </ErpPanel>

      {ready && (
        <ErpPanel title="Revisions">
          <div className="border-b border-edge p-3">
            <Field label="Review note / rejection reason (optional)" dense>
              <TextInput
                value={decisionNote}
                onChange={(e) => setDecisionNote(e.target.value)}
                placeholder="Explain approval, rejection, or restore decision…"
                disabled={!canManage || locked}
              />
            </Field>
          </div>
          <ul className="divide-y divide-edge">
            {(revisions.data ?? []).map((rev) => {
              const st = String(rev.status ?? 'pending').toLowerCase();
              return (
                <li key={rev.id} className="flex flex-col gap-1.5 px-3 py-2.5">
                  <div className="flex items-center justify-between gap-2">
                    <span className={cn(chromeText.sm, 'font-medium text-ink')}>
                      <FlagIcon aria-hidden="true" className="me-1 inline size-3.5 text-ink3" />
                      {rev.version ? `v${rev.version}` : rev.id.slice(0, 8)}
                    </span>
                    <Chip tone={isPublished(st) ? 'good' : st === 'rejected' ? 'bad' : 'warn'}>
                      {st}
                    </Chip>
                  </div>
                  {rev.change_summary && (
                    <p className={cn(chromeText.xs, 'text-ink2')}>{rev.change_summary}</p>
                  )}
                  <div className="flex flex-wrap items-center gap-1.5 pt-1">
                    {st === 'pending' || st === 'pending_approval' ? (
                      <>
                        <Btn
                          size="xs"
                          variant="primary"
                          {...manageControl(canManage, locked)}
                          icon={<CheckIcon className="size-3" />}
                          onClick={() => void handleDecide(rev.id, 'approve')}
                        >
                          Approve
                        </Btn>
                        <Btn
                          size="xs"
                          variant="quiet"
                          {...manageControl(canManage, locked)}
                          icon={<XIcon className="size-3" />}
                          onClick={() => void handleDecide(rev.id, 'reject')}
                        >
                          Reject
                        </Btn>
                      </>
                    ) : (
                      <Btn
                        size="xs"
                        variant="quiet"
                        {...manageControl(canManage, locked)}
                        icon={<RotateCcwIcon className="size-3" />}
                        onClick={() => void handleDecide(rev.id, 'request-live-restore')}
                      >
                        Restore live
                      </Btn>
                    )}
                  </div>
                </li>
              );
            })}
            {!revisions.loading && (revisions.data?.length ?? 0) === 0 && (
              <li className="px-3 py-6 text-center text-xs text-ink3">
                No feature flag revisions recorded yet.
              </li>
            )}
          </ul>
        </ErpPanel>
      )}
      {prompt}
    </div>
  );
}
