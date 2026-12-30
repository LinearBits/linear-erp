import { useMemo, useRef, useState, type FormEvent } from 'react';
import { cn, TextInput, useToast } from '@linearbits/sdk/ui';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useErpCurrency } from '@erp/hooks/useErpSession';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpLoading } from '@erp/components/ErpLoading';
import { LoadFailed } from '@erp/components/HubParts';
import { LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { ErpSection, ErpStack, ErpSwitch } from '@erp/components/PageKit';
import {
  changedRuleValues,
  currentRuleValues,
  parseRuleInput,
  ruleInputText,
  type RuleGroup,
  type RuleValue,
  type StoreRule,
} from '../lib/storeRules';
import { useModuleSettingsRows } from '../lib/data';
import { errorText } from '../lib/common';
import { PrinterRuleInput } from './PrinterRuleInput';
import { SettingCards, SettingRow, SettingRows, SETTINGS_COLUMN } from './SettingRows';
import { ReadOnlyNote, SaveBar } from './SettingsParts';
import { useSettingsDraftGuard } from './useSettingsDraftGuard';
import {
  useFieldErrors,
  useFocusKeeper,
  useInvalidFocus,
  useReportDirty,
  useSaveError,
  useSettingsDraft,
} from './settingsForm';

type Draft = Record<string, string | boolean>;
type HeadingLevel = 2 | 3;

const rulesOf = (group: RuleGroup) => group.sections.flatMap((s) => s.rules);

function draftOf(group: RuleGroup, values: Readonly<Record<string, RuleValue>>): Draft {
  const draft: Draft = {};
  for (const rule of rulesOf(group)) {
    const value = values[rule.key] ?? rule.defaultValue;
    draft[rule.key] = rule.type === 'boolean' ? value === true : ruleInputText(rule, value);
  }
  return draft;
}

function RuleInput({
  rule,
  value,
  error,
  disabled,
  currency,
  onChange,
}: {
  readonly rule: StoreRule;
  readonly value: string | boolean;
  readonly error: string | undefined;
  readonly disabled: boolean;
  readonly currency: string | undefined;
  readonly onChange: (value: string | boolean) => void;
}) {
  if (rule.type === 'boolean') {
    return (
      <ErpSwitch
        className="settings-row"
        label={rule.label}
        hint={rule.hint}
        checked={value === true}
        disabled={disabled}
        onChange={onChange}
      />
    );
  }
  if (rule.type === 'printer') {
    return (
      <PrinterRuleInput
        rule={rule}
        value={String(value)}
        error={error}
        disabled={disabled}
        onChange={onChange}
      />
    );
  }
  const amount = rule.type === 'number' && !rule.label.includes('%') && currency;
  return (
    <SettingRow
      label={amount ? `${rule.label} (${currency})` : rule.label}
      hint={rule.hint}
      error={error}
    >
      {(id) => (
        <TextInput
          id={id}
          name={rule.key}
          autoComplete="off"
          inputMode={rule.type === 'digits' ? 'numeric' : 'decimal'}
          type={rule.type === 'digits' ? 'text' : 'number'}
          step={rule.type === 'integer' ? 1 : 'any'}
          min={rule.min}
          max={rule.max}
          maxLength={rule.maxLength}
          disabled={disabled}
          value={String(value)}
          onChange={(e) => onChange(e.target.value)}
        />
      )}
    </SettingRow>
  );
}

function RulesFormBody({
  group,
  saved,
  canWrite,
  level,
  onDirtyChange,
}: {
  readonly group: RuleGroup;
  readonly saved: Readonly<Record<string, RuleValue>>;
  readonly canWrite: boolean;
  readonly level: HeadingLevel;
  readonly onDirtyChange: ((dirty: boolean) => void) | undefined;
}) {
  const toast = useToast();
  const currency = useErpCurrency();
  const formRef = useRef<HTMLFormElement>(null);
  const initial = useMemo(() => draftOf(group, saved), [group, saved]);
  const { draft, saved: baseline, dirty, setDraft, discard, markSaved } = useSettingsDraft(initial);
  const [error, setError] = useSaveError(baseline);
  const { errors: fieldErrors, report: reportErrors, clear: clearError } = useFieldErrors(baseline);
  const [saving, setSaving] = useState(false);
  const holdFocus = useFocusKeeper(formRef, saving);
  const reportInvalid = useInvalidFocus(formRef);
  const prompt = useSettingsDraftGuard(onDirtyChange ? false : dirty);
  useReportDirty(dirty, onDirtyChange);

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (!canWrite || saving) return;
    const next: Record<string, RuleValue> = {};
    const problems: Record<string, string> = {};
    for (const rule of rulesOf(group)) {
      const input = draft[rule.key];
      if (typeof input === 'boolean') {
        next[rule.key] = input;
        continue;
      }
      if (input === baseline[rule.key]) continue;
      const parsed = parseRuleInput(rule, input ?? '');
      if ('error' in parsed) problems[rule.key] = parsed.error;
      else next[rule.key] = parsed.value;
    }
    reportErrors(problems);
    if (Object.keys(problems).length > 0) {
      setError(null);
      reportInvalid();
      return;
    }
    const values = changedRuleValues(group, saved, { ...saved, ...next });
    holdFocus();
    if (values.length === 0) {
      markSaved(draft);
      return;
    }
    setSaving(true);
    setError(null);
    try {
      await callErpFunction('saveModuleSettings', { category: group.category, values });
      markSaved(draft);
      invalidateErpResources(`settings:rules:${group.category}`);
      toast.push(`${group.title} rules saved`, 'success');
    } catch (err) {
      setError(errorText(err, 'Could not save these rules.'));
    } finally {
      setSaving(false);
    }
  };

  const change = (key: string, value: string | boolean) => {
    setDraft((prev) => ({ ...prev, [key]: value }));
    clearError(key);
  };

  return (
    <ErpStack
      as="form"
      tight
      ref={formRef}
      tabIndex={-1}
      onSubmit={(e) => void submit(e)}
      className={cn(SETTINGS_COLUMN, 'outline-none')}
      aria-label={`${group.title} rules`}
    >
      {!canWrite && (
        <ReadOnlyNote>You can see these rules. An owner or admin can change them.</ReadOnlyNote>
      )}
      {error && <ErpFormError>{error}</ErpFormError>}
      <SettingCards>
        {group.sections.map((section) => (
          <ErpSection key={section.title} title={section.title} level={level}>
            <SettingRows>
              {section.rules.map((rule) => (
                <RuleInput
                  key={rule.key}
                  rule={rule}
                  value={draft[rule.key] ?? ''}
                  error={fieldErrors[rule.key]}
                  disabled={!canWrite || saving}
                  currency={currency}
                  onChange={(value) => change(rule.key, value)}
                />
              ))}
            </SettingRows>
          </ErpSection>
        ))}
      </SettingCards>
      {canWrite && (
        <SaveBar
          dirty={dirty}
          saving={saving}
          saveLabel={`Save ${group.title.toLowerCase()} rules`}
          onDiscard={() => {
            holdFocus();
            discard();
            setError(null);
            clearError();
          }}
        />
      )}
      {prompt}
    </ErpStack>
  );
}

/**
 * One rule group's form (`getModuleSettings` / `saveModuleSettings`): loads
 * the company's rows, shows the saved value or the backend default, and saves
 * only the keys that changed. A value the backend would refuse is marked on
 * its own field, which takes focus. `level` 3 sits the panels under a group
 * heading.
 */
export function RulesForm({
  group,
  level = 2,
  onDirtyChange,
}: {
  readonly group: RuleGroup;
  readonly level?: HeadingLevel | undefined;
  /** For a page that can switch this form away: it then owns the unsaved-changes prompt. */
  readonly onDirtyChange?: ((dirty: boolean) => void) | undefined;
}) {
  const settings = useModuleSettingsRows(group.category);
  const saved = useMemo(
    () =>
      settings.data === undefined ? null : currentRuleValues(group, settings.data?.rows ?? []),
    [group, settings.data],
  );

  const readError = settings.lastError ?? settings.error;
  if (readError && settings.data === undefined) {
    return (
      <LoadFailed
        title={`Could not load the ${group.title.toLowerCase()} rules`}
        error={readError}
        onRetry={settings.reload}
      />
    );
  }
  if (saved === null) {
    return <ErpLoading label={`Loading ${group.title.toLowerCase()} rules…`} />;
  }
  return (
    <>
      {readError && (
        <RefreshFailed
          quiet
          what={`the ${group.title.toLowerCase()} rules`}
          error={readError}
          onRetry={settings.reload}
        />
      )}
      <RulesFormBody
        key={group.category}
        group={group}
        saved={saved}
        canWrite={settings.data?.can_write === true && !readError && !settings.loading}
        level={level}
        onDirtyChange={onDirtyChange}
      />
    </>
  );
}
