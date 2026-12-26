import { useState } from 'react';
import { ScrollTextIcon } from 'lucide-react';
import { Chip, chromeText, cn, Field, INPUT_CLS, useToast } from '@linearbits/sdk/ui';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { LoadFailed } from '@erp/components/HubParts';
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
  const [pending, setPending] = useState<number | null>(null);
  const [saving, setSaving] = useState(false);
  const current = saved.data;
  const nextDays = pending === STANDARD_PERIOD ? (current?.standardDays ?? 0) : (pending ?? 0);
  const shorter = current !== undefined && pending !== null && nextDays < current.days;

  const apply = async () => {
    if (pending === null) return;
    setSaving(true);
    try {
      const next = await saveAuditRetention(pending);
      invalidateErpResources(KEY);
      toast.push(`The audit log is kept for ${periodLabel(next.days)}`, 'success');
      setPending(null);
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
          <Field
            label="Keep entries for"
            hint={`Many countries ask a business to keep its records for five to ten years. The shortest is ${periodLabel(current.minDays)}.`}
          >
            <select
              className={cn(INPUT_CLS, 'erp-select w-full sm:max-w-xs')}
              value={String(current.standard ? STANDARD_PERIOD : current.days)}
              disabled={!canEdit || saving}
              onChange={(event) => setPending(Number(event.target.value))}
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
            ? `Entries older than ${periodLabel(nextDays)} are deleted the next night and cannot be brought back.`
            : `New and existing entries are kept for ${periodLabel(nextDays)}. Entries already deleted do not come back.`
        }
        confirmLabel={shorter ? 'Keep for less time' : 'Apply'}
        tone={shorter ? 'danger' : 'primary'}
        busy={saving}
        onClose={() => setPending(null)}
        onConfirm={() => void apply()}
      />
    </SettingsSection>
  );
}
