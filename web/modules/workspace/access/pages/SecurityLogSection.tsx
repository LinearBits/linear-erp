import { useState } from 'react';
import { ScrollTextIcon } from 'lucide-react';
import { Chip, chromeText, cn, Field, INPUT_CLS, useToast } from '@linearbits/sdk/ui';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { LoadFailed } from '@erp/components/HubParts';
import { LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { addDays, dayLongLabel, localIsoDay } from '@erp/kit/days';
import { ConfirmDialog } from '@erp/components/Sheet';
import {
  getAuditRetention,
  periodChoices,
  periodLabel,
  saveAuditRetention,
  STANDARD_PERIOD,
} from '../lib/auditRetention';
import { errorText } from '../lib/format';
import { SettingsSection, SettingsSkeleton } from '../components/SettingsSection';

const KEY = 'access:security:log-retention';

/** How long the audit log is kept; a change is confirmed because a shorter period deletes entries. */
export function LogRetentionSection({ canEdit }: { readonly canEdit: boolean }) {
  const toast = useToast();
  const saved = useErpResource(KEY, getAuditRetention);
  const [proposal, setProposal] = useState<{
    period: number;
    original: number;
    standardDays: number;
  } | null>(null);
  const [saving, setSaving] = useState(false);
  const current = saved.data;
  const stale =
    proposal !== null &&
    (proposal.original !== current?.days || proposal.standardDays !== current.standardDays);
  const pending = canEdit && !stale && !saved.lastError ? (proposal?.period ?? null) : null;
  const nextDays = pending === STANDARD_PERIOD ? (current?.standardDays ?? 0) : (pending ?? 0);
  const shorter = current !== undefined && pending !== null && nextDays < current.days;
  const cutoff = (period: number) => dayLongLabel(addDays(localIsoDay(), -period));

  const apply = async () => {
    if (pending === null || saving) return;
    setSaving(true);
    try {
      const next = await saveAuditRetention(pending);
      invalidateErpResources(KEY);
      toast.push(`The audit log is kept for ${periodLabel(next.days)}`, 'success');
      setProposal(null);
    } catch (err) {
      toast.push(errorText(err, 'The period did not save.'), 'error');
    } finally {
      setSaving(false);
    }
  };

  return (
    <SettingsSection
      title="Audit log"
      icon={ScrollTextIcon}
      description="How long the record of who changed what is kept. Nobody can edit or delete an entry; it goes only when it is older than this."
      badge={
        current && (
          <Chip tone="muted" icon={null}>
            {periodLabel(current.days)}
          </Chip>
        )
      }
    >
      {saved.error && !current ? (
        <LoadFailed
          bare
          title="The period could not load"
          error={saved.error}
          onRetry={saved.reload}
        />
      ) : !current ? (
        <SettingsSkeleton />
      ) : (
        <>
          {saved.lastError && (
            <RefreshFailed
              quiet
              what="the latest retention policy"
              error={saved.lastError}
              onRetry={saved.reload}
            />
          )}
          {stale && (
            <p role="status" className={cn(chromeText.sm, 'text-warn')}>
              The retention policy changed. Review the current period before choosing again.
            </p>
          )}
          <p className={cn(chromeText.sm, 'text-ink2')}>
            {current.standard ? 'Workspace standard' : 'Custom period'} · {current.days} days.{' '}
            Approximate cutoff today {cutoff(current.days)}.
          </p>
          <Field
            label="Keep entries for"
            hint={`Many countries ask a business to keep its records for five to ten years. The shortest is ${periodLabel(current.minDays)}.`}
          >
            <select
              className={cn(INPUT_CLS, 'erp-select w-full sm:max-w-xs')}
              value={String(current.standard ? STANDARD_PERIOD : current.days)}
              disabled={!canEdit || saving || Boolean(saved.lastError)}
              onChange={(event) =>
                setProposal({
                  period: Number(event.target.value),
                  original: current.days,
                  standardDays: current.standardDays,
                })
              }
            >
              {periodChoices(current).map((choice) => (
                <option key={choice.value} value={String(choice.value)}>
                  {choice.label}
                </option>
              ))}
            </select>
          </Field>
          {!canEdit && (
            <p className={cn(chromeText.xs, 'text-ink3')}>Only the workspace owner changes this.</p>
          )}
        </>
      )}
      <ConfirmDialog
        open={pending !== null}
        title="Change how long the audit log is kept"
        body={
          shorter
            ? `Entries older than ${periodLabel(nextDays)} are deleted the next night and cannot be brought back. Approximate cutoff today ${cutoff(nextDays)}.`
            : `New and existing entries are kept for ${periodLabel(nextDays)}. Entries already deleted do not come back. Approximate cutoff today ${cutoff(nextDays)}.`
        }
        confirmLabel={shorter ? 'Keep for less time' : 'Apply'}
        tone={shorter ? 'danger' : 'primary'}
        busy={saving}
        onClose={() => setProposal(null)}
        onConfirm={() => void apply()}
      />
    </SettingsSection>
  );
}
