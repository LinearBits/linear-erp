import { useEffect, useId, useMemo, useRef, useState, type FormEvent } from 'react';
import {
  chromeText,
  cn,
  DialogStepFooter,
  DialogStepTabs,
  dialogTabPanelProps,
  Field,
  PillChoiceGroup,
  TextArea,
  TextInput,
  useDialogTabs,
  type DialogStepTabItem,
} from '@linearbits/sdk/ui';
import type { CustomFieldType, ErpCustomField } from '@erp-platform/api/customFields';
import { ErpFormError, focusFirstInvalid } from '@erp/components/ErpFormError';
import { Sheet } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import {
  OWN_FIELD_TYPES,
  choiceError,
  ownFieldDraft,
  ownFieldTypeLabel,
  type OwnFieldDraft,
} from '../lib/ownFields';

function Tick({
  label,
  hint,
  checked,
  onChange,
}: {
  readonly label: string;
  readonly hint: string;
  readonly checked: boolean;
  readonly onChange: (checked: boolean) => void;
}) {
  const hintId = useId();
  return (
    <div>
      <label className={cn(chromeText.sm, 'flex min-h-8 items-center gap-2 text-ink')}>
        <input
          type="checkbox"
          className="size-4 accent-[var(--accent)]"
          checked={checked}
          aria-describedby={hintId}
          onChange={(event) => onChange(event.target.checked)}
        />
        {label}
      </label>
      <p id={hintId} className={cn(chromeText.xs, 'm-0 ps-6 text-ink3')}>
        {hint}
      </p>
    </div>
  );
}

/** Adds a field of the company's own, or changes one. What it holds is settled when it is added. */
export function OwnFieldSheet({
  field,
  copy,
  recordLabel,
  offerAllCompanies,
  saving,
  error,
  onSave,
  onClose,
}: {
  readonly field: ErpCustomField | null;
  readonly copy?: ErpCustomField | undefined;
  readonly recordLabel: string;
  /** The viewer runs the whole workspace, and it has more than one company. */
  readonly offerAllCompanies: boolean;
  readonly saving: boolean;
  readonly error: string | null;
  readonly onSave: (draft: OwnFieldDraft) => void;
  readonly onClose: () => void;
}) {
  const formId = useId();
  const formRef = useRef<HTMLFormElement>(null);
  const nameRef = useRef<HTMLInputElement>(null);
  const [initial] = useState(() =>
    copy ? { ...ownFieldDraft(copy), label: '', allCompanies: false } : ownFieldDraft(field),
  );
  const [draft, setDraft] = useState(initial);
  const [attempt, setAttempt] = useState(0);
  const nameError = draft.label.trim() ? undefined : 'Enter a field name.';
  const optionsError = choiceError(draft);
  const change = (patch: Partial<OwnFieldDraft>) => setDraft((now) => ({ ...now, ...patch }));
  const dirty = JSON.stringify(draft) !== JSON.stringify(initial);
  const { guard, prompt } = useUnsavedChanges(dirty);
  const tabIds = useMemo(() => ['definition', 'rules'] as const, []);
  const tabs = useDialogTabs(tabIds, { resetKey: field?.id ?? copy?.id ?? 'new' });
  useEffect(() => nameRef.current?.focus(), []);
  useEffect(() => {
    if (attempt > 0) focusFirstInvalid(formRef.current);
  }, [attempt]);
  const submit = (event: FormEvent) => {
    event.preventDefault();
    if (saving) return;
    if (nameError || optionsError) {
      tabs.setActiveTab('definition');
      setAttempt((current) => current + 1);
      return;
    }
    onSave(draft);
  };
  const defErrCount = attempt > 0 ? (nameError ? 1 : 0) + (optionsError ? 1 : 0) : 0;
  const defReady = !nameError && !optionsError;
  const rulesSet =
    (draft.help.trim() ? 1 : 0) +
    (draft.required ? 1 : 0) +
    (draft.inList ? 1 : 0) +
    (draft.allCompanies ? 1 : 0);
  const stepTabItems: readonly DialogStepTabItem<'definition' | 'rules'>[] = [
    {
      id: 'definition',
      label: 'Definition',
      description:
        defErrCount > 0
          ? `${defErrCount} ${defErrCount === 1 ? 'error' : 'errors'}`
          : defReady
            ? ownFieldTypeLabel(draft.type)
            : 'Required',
      status: defErrCount > 0 ? 'error' : defReady ? 'complete' : 'pending',
    },
    {
      id: 'rules',
      label: 'Display & Rules',
      description: rulesSet > 0 ? `${rulesSet} active` : 'Optional',
      status: rulesSet > 0 ? 'complete' : 'optional',
    },
  ];
  return (
    <>
      <Sheet
        size="lg"
        open
        onClose={() => guard(onClose)}
        title={
          field ? `Change “${field.label}”` : copy ? `Duplicate “${copy.label}”` : 'Add a field'
        }
        subtitle={recordLabel}
        scrollResetKey={tabs.activeTab}
        tabs={
          <DialogStepTabs
            idPrefix={formId}
            surface="overlay"
            aria-label="Custom field sections"
            items={stepTabItems}
            value={tabs.activeTab}
            onChange={tabs.setActiveTab}
          />
        }
        shortcutHint={null}
        footer={
          <DialogStepFooter
            stepIndex={tabs.stepIndex}
            stepCount={tabs.stepCount}
            nextStepLabel={tabs.nextTabId === 'rules' ? 'Display & Rules' : undefined}
            onBack={tabs.goBack}
            onNext={tabs.goNext}
            onCancel={() => guard(onClose)}
            formId={formId}
            submitLabel={field ? 'Save' : 'Add field'}
            submitting={saving}
            allowEarlySubmit
          />
        }
      >
        <form
          id={formId}
          ref={formRef}
          noValidate
          onSubmit={submit}
          className="flex flex-col gap-3"
        >
          {error && <ErpFormError>{error}</ErpFormError>}
          {tabs.activeTab === 'definition' ? (
            <div className="flex flex-col gap-3" {...dialogTabPanelProps(formId, 'definition')}>
              <Field
                label="Name"
                required
                error={attempt ? nameError : undefined}
                hint="What people see on the form, for example “Delivery area”."
              >
                <TextInput
                  placeholder="Delivery zone"
                  ref={nameRef}
                  required
                  maxLength={80}
                  value={draft.label}
                  onChange={(event) => change({ label: event.target.value })}
                />
              </Field>
              {field ? (
                <p className={cn(chromeText.sm, 'm-0 text-ink2')}>
                  Holds: {ownFieldTypeLabel(field.type)}. This cannot change once the field is
                  added.
                </p>
              ) : (
                <div className="flex flex-col gap-1.5">
                  <span className={cn(chromeText.sm, 'font-medium text-ink')}>Holds</span>
                  <PillChoiceGroup
                    aria-label="Holds"
                    value={draft.type}
                    onChange={(value) => change({ type: value as CustomFieldType })}
                    options={OWN_FIELD_TYPES.map((option) => ({
                      value: option.value,
                      label: option.label,
                    }))}
                  />
                  <p className={cn(chromeText.xs, 'm-0 text-ink3')}>This cannot change later.</p>
                </div>
              )}
              {draft.type === 'choice' && (
                <Field
                  label="Choices"
                  required
                  error={attempt ? optionsError : undefined}
                  hint="One on each line. Records that hold a choice you take away keep it."
                >
                  <TextArea
                    placeholder={'North\nSouth\nCity center'}
                    rows={5}
                    required
                    value={draft.options}
                    onChange={(event) => change({ options: event.target.value })}
                  />
                </Field>
              )}
            </div>
          ) : (
            <div className="flex flex-col gap-3" {...dialogTabPanelProps(formId, 'rules')}>
              <Field label="Help text" hint="A short note under the field. You can leave it empty.">
                <TextInput
                  placeholder="Used to plan the delivery routes."
                  maxLength={200}
                  value={draft.help}
                  onChange={(event) => change({ help: event.target.value })}
                />
              </Field>
              <Tick
                label="Has to be filled in"
                hint="Asked for when someone adds a record on a form or in an import. Records made at the till or by the system do not ask for it."
                checked={draft.required}
                onChange={(required) => change({ required })}
              />
              <Tick
                label="Show as a column in the list"
                hint="Anyone can still turn the column on or off for themselves."
                checked={draft.inList}
                onChange={(inList) => change({ inList })}
              />
              {!field && offerAllCompanies && (
                <Tick
                  label="Give it to every company"
                  hint="Otherwise only the company you have open has it. This cannot change later."
                  checked={draft.allCompanies}
                  onChange={(allCompanies) => change({ allCompanies })}
                />
              )}
            </div>
          )}
        </form>
      </Sheet>
      {prompt}
    </>
  );
}
