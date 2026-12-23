import { useId, useMemo, useRef, useState, type FormEvent } from 'react';
import {
  chromeText,
  cn,
  Field,
  INPUT_CLS,
  TextArea,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpLoading } from '@erp/components/ErpLoading';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpGrid, ErpSection, ErpStack, ErpSwitch, sectionIdFrom } from '@erp/components/PageKit';
import { RefPicker } from '@erp/components/RefPicker';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { useSettingsNavigationGuard } from '@erp/hooks/useErpConfiguration';
import {
  changedSettingValues,
  currentSettingValues,
  describeSetting,
  parseSettingInput,
  schemaFields,
  settingInputValue,
  type ModuleSettingsSchema,
  type SettingField,
  type SettingValue,
} from '../lib/settingsSchema';
import { useModuleSettingsRows } from '../data';
import { errorText, isRefused } from '../lib/common';
import { SettingsGroup, SettingsSectionNav } from './BusinessSettingsLayout';
import { ReadOnlyNote, SaveBar } from './SettingsParts';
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

function labelWithUnit(field: SettingField): string {
  return (field.type === 'integer' || field.type === 'number') && field.unit
    ? `${field.label} (${field.unit})`
    : field.label;
}

function SettingControl({
  field,
  value,
  error,
  disabled,
  onChange,
}: {
  readonly field: SettingField;
  readonly value: string | boolean;
  readonly error: string | undefined;
  readonly disabled: boolean;
  readonly onChange: (value: string | boolean) => void;
}) {
  const id = useId();
  const help = { error, ...(field.hint ? { hint: field.hint } : {}) };
  switch (field.type) {
    case 'boolean':
      return (
        <ErpSwitch
          label={field.label}
          hint={field.hint}
          checked={value === true}
          disabled={disabled}
          onChange={onChange}
          className="settings-row py-1 sm:col-span-2"
        />
      );
    case 'select':
      return (
        <Field label={field.label} {...help}>
          <select
            name={field.key}
            className={cn(INPUT_CLS, 'erp-select')}
            disabled={disabled}
            value={String(value)}
            onChange={(e) => onChange(e.target.value)}
          >
            {field.options.map((o) => (
              <option key={String(o.value)} value={String(o.value)}>
                {o.label}
              </option>
            ))}
          </select>
        </Field>
      );
    case 'longtext':
      return (
        <Field label={field.label} {...help} className="sm:col-span-2">
          <TextArea
            name={field.key}
            maxLength={field.maxLength}
            disabled={disabled}
            value={String(value)}
            onChange={(e) => onChange(e.target.value)}
          />
        </Field>
      );
    case 'warehouse':
    case 'income-account': {
      const account = field.type === 'income-account';
      const empty = account ? 'None' : 'Company default';
      return (
        <div className="flex flex-col gap-1">
          <span id={id} className={cn(chromeText.xs, 'font-medium text-ink2')}>
            {field.label}
          </span>
          {disabled ? (
            <TextInput
              disabled
              aria-labelledby={id}
              aria-describedby={field.hint ? `${id}-hint` : undefined}
              value={value ? describeSetting(field, value) : empty}
              readOnly
            />
          ) : (
            <RefPicker
              entity={account ? 'Account' : 'Warehouse'}
              {...(account ? { filter: { account_type: 'revenue', is_active: true } } : {})}
              name={field.key}
              label={field.label}
              value={String(value)}
              onChange={(next) => onChange(next)}
              placeholder={empty}
              aria-describedby={field.hint ? `${id}-hint` : undefined}
            />
          )}
          {field.hint && (
            <span id={`${id}-hint`} className={cn(chromeText.xs, 'text-ink3')}>
              {field.hint}
            </span>
          )}
        </div>
      );
    }
    default:
      return (
        <Field label={labelWithUnit(field)} {...help}>
          <TextInput
            name={field.key}
            autoComplete="off"
            type={field.type === 'time' ? 'time' : field.type === 'text' ? 'text' : 'number'}
            inputMode={
              field.type === 'integer' ? 'numeric' : field.type === 'number' ? 'decimal' : undefined
            }
            step={field.type === 'integer' ? 1 : field.type === 'number' ? 'any' : undefined}
            min={field.type === 'integer' || field.type === 'number' ? field.min : undefined}
            max={field.type === 'integer' || field.type === 'number' ? field.max : undefined}
            maxLength={field.type === 'text' ? field.maxLength : undefined}
            disabled={disabled}
            value={String(value)}
            onChange={(e) => onChange(e.target.value)}
          />
        </Field>
      );
  }
}

function SchemaFormBody({
  schema,
  saved,
  canWrite,
  level,
  withSectionNavigation,
  onDirtyChange,
}: {
  readonly schema: ModuleSettingsSchema;
  readonly saved: Readonly<Record<string, SettingValue>>;
  readonly canWrite: boolean;
  readonly level: HeadingLevel;
  readonly withSectionNavigation: boolean;
  readonly onDirtyChange: ((dirty: boolean) => void) | undefined;
}) {
  const toast = useToast();
  const formRef = useRef<HTMLFormElement>(null);
  const initial = useMemo(() => {
    const draft: Draft = {};
    for (const field of schemaFields(schema)) {
      draft[field.key] = settingInputValue(field, saved[field.key] ?? field.defaultValue);
    }
    return draft;
  }, [schema, saved]);
  const { draft, saved: baseline, dirty, setDraft, discard, markSaved } = useSettingsDraft(initial);
  const [error, setError] = useSaveError(baseline);
  const { errors: fieldErrors, report: reportErrors, clear: clearError } = useFieldErrors(baseline);
  const [saving, setSaving] = useState(false);
  const holdFocus = useFocusKeeper(formRef, saving);
  const reportInvalid = useInvalidFocus(formRef);
  const standaloneDirty = !onDirtyChange && dirty;
  const { guard, prompt } = useUnsavedChanges(standaloneDirty);
  useSettingsNavigationGuard(standaloneDirty ? guard : undefined);
  useReportDirty(dirty, onDirtyChange);

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (!canWrite || saving) return;
    const next: Record<string, SettingValue> = {};
    const problems: Record<string, string> = {};
    for (const field of schemaFields(schema)) {
      const input = draft[field.key];
      if (input === undefined || input === baseline[field.key]) continue;
      const parsed = parseSettingInput(field, input);
      if ('error' in parsed) problems[field.key] = parsed.error;
      else next[field.key] = parsed.value;
    }
    reportErrors(problems);
    if (Object.keys(problems).length > 0) {
      setError(null);
      reportInvalid();
      return;
    }
    const values = changedSettingValues(schema, saved, { ...saved, ...next });
    holdFocus();
    if (values.length === 0) {
      markSaved(draft);
      return;
    }
    setSaving(true);
    setError(null);
    try {
      await callErpFunction('saveModuleSettings', { category: schema.category, values });
      markSaved(draft);
      invalidateErpResources(`settings:rules:${schema.category}`);
      toast.push(`${schema.title} settings saved`, 'success');
    } catch (err) {
      setError(errorText(err, 'Could not save these settings.'));
    } finally {
      setSaving(false);
    }
  };

  const change = (key: string, value: string | boolean) => {
    setDraft((prev) => ({ ...prev, [key]: value }));
    clearError(key);
  };

  const sectionLinks = schema.sections.map(({ title }) => ({
    id: sectionIdFrom(title),
    label: title,
  }));
  const sections = schema.sections.map((section) => {
    const controls = (
      <div
        className={cn(
          'grid items-start gap-4 sm:grid-cols-2',
          withSectionNavigation && 'rounded-[var(--radius)] border border-edge bg-panel p-4',
        )}
      >
        {section.fields.map((field) => (
          <SettingControl
            key={field.key}
            field={field}
            value={draft[field.key] ?? ''}
            error={fieldErrors[field.key]}
            disabled={!canWrite || saving}
            onChange={(value) => change(field.key, value)}
          />
        ))}
      </div>
    );
    return withSectionNavigation ? (
      <SettingsGroup key={section.title} id={sectionIdFrom(section.title)} title={section.title}>
        {controls}
      </SettingsGroup>
    ) : (
      <ErpSection key={section.title} title={section.title} level={level} padded>
        {controls}
      </ErpSection>
    );
  });

  return (
    <ErpStack
      as="form"
      tight
      ref={formRef}
      tabIndex={-1}
      onSubmit={(e) => void submit(e)}
      className="outline-none"
      aria-label={`${schema.title} settings`}
    >
      {withSectionNavigation && sectionLinks.length > 1 && (
        <SettingsSectionNav sections={sectionLinks} />
      )}
      {!canWrite && (
        <ReadOnlyNote>You can see these settings. An owner or admin can change them.</ReadOnlyNote>
      )}
      {error && <ErpFormError>{error}</ErpFormError>}
      {withSectionNavigation ? (
        <ErpStack>{sections}</ErpStack>
      ) : (
        <ErpGrid min="26rem" align="start">
          {sections}
        </ErpGrid>
      )}
      {canWrite && (
        <SaveBar
          dirty={dirty}
          saving={saving}
          saveLabel={`Save ${schema.title.replace(/\b[A-Z][a-z]+\b/g, (w) => w.toLowerCase())} settings`}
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
 * A typed settings form for one `system_settings` category; `level` 3 sits it
 * under a group heading. `quietFailure` is for a form whose category another
 * form on the page also reads: that one announces a failed read and offers
 * the retry, so this one does neither.
 */
export function SchemaSettingsForm({
  schema,
  level = 2,
  quietFailure = false,
  withSectionNavigation = false,
  onDirtyChange,
}: {
  readonly schema: ModuleSettingsSchema;
  readonly level?: HeadingLevel | undefined;
  readonly quietFailure?: boolean | undefined;
  readonly withSectionNavigation?: boolean | undefined;
  /** For a page that can switch this form away: it then owns the unsaved-changes prompt. */
  readonly onDirtyChange?: ((dirty: boolean) => void) | undefined;
}) {
  const settings = useModuleSettingsRows(schema.category);
  const saved = useMemo(
    () =>
      settings.data === undefined ? null : currentSettingValues(schema, settings.data?.rows ?? []),
    [schema, settings.data],
  );
  const readError = settings.lastError ?? settings.error;
  const refused = isRefused(settings.lastErrorStatus ?? settings.errorStatus);
  if (readError && (settings.data === undefined || refused)) {
    return (
      <LoadFailed
        title={
          refused
            ? 'You don’t have access to these settings'
            : `Could not load the ${schema.title} settings`
        }
        error={refused ? undefined : readError}
        onRetry={quietFailure || refused ? undefined : settings.reload}
        quiet={quietFailure}
      />
    );
  }
  if (saved === null) {
    return <ErpLoading label={`Loading ${schema.title} settings…`} />;
  }
  return (
    <>
      {readError && !quietFailure && (
        <p className={cn(chromeText.sm, 'text-warn')} role="status">
          Could not refresh. Showing the last loaded settings.
        </p>
      )}
      <SchemaFormBody
        key={schema.category}
        schema={schema}
        saved={saved}
        canWrite={settings.data?.can_write === true}
        level={level}
        withSectionNavigation={withSectionNavigation}
        onDirtyChange={onDirtyChange}
      />
    </>
  );
}
