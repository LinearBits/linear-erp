import { useId, useRef, useState, type FormEvent } from 'react';
import { useNavigate } from 'react-router-dom';
import {
  Btn,
  chromeText,
  cn,
  Field,
  INPUT_CLS,
  TextArea,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import type { ErpEntityField, ErpRecord } from '@erp/kit/entity';
import { addDays, isIsoDay, localIsoDay, monthEnd } from '@erp/kit/days';
import { countOf, formatMoney } from '@erp/kit/format';
import { createRetryKey } from '@erp/kit/retryKey';
import { createEntity, updateEntity } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useCustomFieldDraft } from '@erp/hooks/useCustomFieldDraft';
import { useErpCan } from '@erp/hooks/useErpSession';
import { CustomFieldInputs } from '@erp/components/CustomFields';
import { FieldInput } from '@erp/components/EntityForm';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpColumns, ErpSection, ErpStack } from '@erp/components/PageKit';
import { PendingChangesBar } from '@erp/components/PendingChangesBar';
import { RefPicker } from '@erp/components/RefPicker';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { composerFields, FIELD_PERMISSION } from '../lib/composerFields';
import { documentPath, text } from '../lib/documents';
import { errorText } from '../lib/format';
import {
  billsOrder,
  createPayload,
  currencyChoices,
  discountError,
  DOC_KINDS,
  draftSignature,
  emptyDraft,
  hasProductLines,
  lineAmount,
  missingFrom,
  updatePayload,
  type DocKind,
  type DocumentDraft,
} from '../lib/orderComposer';
import type { LaidOrderTemplate } from '../lib/orderTemplates';
import { ComposerLines } from './ComposerLines';
import { DocumentTextTemplates } from './DocumentTextTemplates';
import { OrderTemplateBar } from './OrderTemplateBar';
import { useComposerLines } from './useComposerLines';

function QuotationValidity({
  value,
  editing,
  onChange,
}: {
  readonly value: string;
  readonly editing: boolean;
  readonly onChange: (value: string) => void;
}) {
  const today = localIsoDay();
  const choices = [
    ...[7, 14, 30].map((days) => ({ label: `${days} days`, day: addDays(today, days) })),
    { label: 'Month end', day: monthEnd(today) },
    { label: editing ? 'Clear date' : 'Use default', day: '' },
  ];
  return (
    <div className="flex flex-col gap-1">
      <div role="group" aria-label="Quotation validity" className="flex flex-wrap gap-1">
        {choices.map(({ label, day }) => (
          <Btn
            key={label}
            type="button"
            size="xs"
            variant="quiet"
            onClick={() => onChange(day)}
            disabled={day === value}
          >
            {label}
          </Btn>
        ))}
      </div>
      {isIsoDay(value) && (
        <span
          role="status"
          className={cn(chromeText.xs, value < today ? 'text-warn' : 'text-ink2')}
        >
          {value < today
            ? 'This quotation would already be expired.'
            : value === today
              ? 'Expires today.'
              : `Expires in ${countOf((Date.parse(value) - Date.parse(today)) / 86_400_000, 'day')}.`}
        </span>
      )}
    </div>
  );
}

function TotalRow({ label, value }: { readonly label: string; readonly value: string }) {
  return (
    <div className="flex justify-between gap-3">
      <dt className="text-ink3">{label}</dt>
      <dd className="erp-num m-0">{value}</dd>
    </div>
  );
}

/**
 * The form that writes a quotation, a sales order or an invoice: a new one,
 * a copy, or the changes to a saved one (`editing`). A save of a document
 * someone else changed meanwhile is refused by the server; the form then keeps
 * what was typed and offers the saved version (`onReload`).
 */
export function ComposerForm({
  kind,
  kinds,
  onKind,
  start,
  editing,
  company,
  currency,
  onReload,
}: {
  readonly kind: DocKind;
  /** The kinds the role may create, to switch between; empty for an edit or a copy. */
  readonly kinds: readonly DocKind[];
  readonly onKind: (kind: DocKind) => void;
  readonly start: DocumentDraft;
  readonly editing: ErpRecord | null;
  /** Null for a role that may not read it; undefined until it is read. */
  readonly company: Readonly<Record<string, unknown>> | null | undefined;
  readonly currency: string;
  readonly onReload: () => void;
}) {
  const toast = useToast();
  const navigate = useNavigate();
  const can = useErpCan();
  const [draft, setDraft] = useState(start);
  const [laid, setLaid] = useState<LaidOrderTemplate | null>(null);
  const [saved, setSaved] = useState(() => draftSignature(editing ? start : emptyDraft(currency)));
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [outdated, setOutdated] = useState(false);
  const formRef = useRef<HTMLFormElement>(null);
  const retry = useRef(createRetryKey());
  const reasonId = useId();
  const set = (patch: Partial<DocumentDraft>) => setDraft((prev) => ({ ...prev, ...patch }));

  const { label, page } = DOC_KINDS[kind];
  const noun = label.toLowerCase();
  const locked = billsOrder(kind, editing);
  const money = (value: number) => formatMoney(value, draft.currency || currency);
  const model = useComposerLines({
    lines: draft.lines,
    setLines: (next) => setDraft((prev) => ({ ...prev, lines: next(prev.lines) })),
    customerId: draft.customerId,
    listPrices: draft.currency === currency,
  });
  const subtotal = draft.lines.reduce((sum, line) => sum + lineAmount(line), 0);
  const discount = Math.max(0, Number(draft.discount) || 0);
  // On a saved document these are edited on its own page.
  const custom = useCustomFieldDraft(kind, { start: start.custom ?? {} });
  const dirty = draftSignature(draft) !== saved || (!editing && custom.dirty);
  useUnsavedChanges(dirty);
  const missing = missingFrom(kind, draft);
  // A new quotation or invoice picks its currency; until the choices are known
  // it is not saved in one nobody chose.
  const currencyUnknown = kinds.length > 0 && kind !== 'SalesOrder' && company === undefined;
  const pricing = draft.lines.find((line) => !line.manualPrice && line.pricing)?.pricing;
  const priceReason =
    pricing === 'pending'
      ? 'Checking product prices…'
      : pricing === 'unavailable'
        ? 'Enter a price for each product whose price could not be loaded.'
        : null;
  const reason = outdated
    ? 'Load the saved version before saving again.'
    : missing
      ? `${missing} to ${editing ? 'save' : 'create'} it.`
      : (priceReason ??
        discountError(draft.lines) ??
        (currencyUnknown ? `The company's currencies must load before you create it.` : null));
  const blocked = reason !== null || (editing !== null && !dirty);
  const allowed = (field: ErpEntityField) => {
    const permission = FIELD_PERMISSION[field.key];
    return !permission || can(permission);
  };
  const fields = composerFields(kind).filter(allowed);
  const currencies = currencyChoices(company, currency, draft.currency);
  const changeField = (key: string, value: string | boolean) =>
    setDraft((prev) => ({
      ...prev,
      fields: { ...prev.fields, [key]: String(value) },
    }));

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (saving || blocked) return;
    setSaving(true);
    setError(null);
    try {
      const body = { ...createPayload(kind, draft), ...custom.values() };
      const record = editing
        ? await updateEntity(
            kind,
            String(editing.id),
            updatePayload(kind, start, draft),
            text(editing['updated_at']) || undefined,
          )
        : await createEntity(kind, body, retry.current.keyFor(JSON.stringify([kind, body])));
      retry.current.settle();
      invalidateErpResources(`entity:${kind}`);
      toast.push(`${label} ${editing ? 'saved' : 'created'}`, 'success');
      const id = text(record?.id) || text(editing?.id);
      if (id) {
        void navigate(documentPath(page, id));
        return;
      }
      const fresh = { ...emptyDraft(currency), customerId: draft.customerId };
      setDraft(fresh);
      setLaid(null);
      setSaved(draftSignature(fresh));
      custom.reset();
    } catch (err) {
      retry.current.settle(err);
      if ((err as { status?: unknown } | null)?.status === 412) setOutdated(true);
      else setError(errorText(err, `Could not ${editing ? 'save' : 'create'} the ${noun}.`));
    } finally {
      setSaving(false);
    }
  };

  return (
    <>
      <form ref={formRef} onSubmit={(e) => void submit(e)}>
        <fieldset disabled={saving} className="min-w-0">
          {outdated && (
            <div
              role="alert"
              className={cn(
                chromeText.sm,
                'mb-3 flex flex-wrap items-center justify-between gap-2 rounded-[var(--radius)] border border-edge bg-field p-3 text-ink',
              )}
            >
              <span>
                {`Someone else changed this ${noun} while you were editing. Your changes are not saved. Load their version, then make your changes again.`}
              </span>
              <Btn size="xs" variant="primary" onClick={onReload}>
                Load the saved version
              </Btn>
            </div>
          )}
          {error && <ErpFormError>{error}</ErpFormError>}
          <ErpColumns template="minmax(0, 1fr) 20rem">
            <ErpStack className="min-w-0">
              {!locked && (
                <OrderTemplateBar
                  kind={kind}
                  kinds={kinds}
                  onKind={onKind}
                  start={start}
                  draft={draft}
                  laid={laid}
                  currency={currency}
                  allowed={allowed}
                  onChange={(next, nextLaid) => {
                    model.resetQuotes();
                    setDraft(next);
                    setLaid(nextLaid);
                    model.requote(next.customerId, next.lines, next.currency === currency);
                  }}
                />
              )}
              <ErpSection
                id="header-customer"
                title="Header and customer"
                padded
                landmark
                bodyClassName="grid gap-[var(--erp-gap,0.5rem)] sm:grid-cols-2"
              >
                {kinds.length > 0 && (
                  <Field label="Document type" dense>
                    <select
                      className={cn(INPUT_CLS, 'erp-select')}
                      value={kind}
                      onChange={(e) => {
                        const next = kinds.find((option) => option === e.target.value) ?? kind;
                        if (next === 'SalesOrder' && draft.currency !== currency) {
                          set({ currency });
                          model.requote(draft.customerId, draft.lines, true);
                        }
                        onKind(next);
                      }}
                    >
                      {kinds.map((option) => (
                        <option key={option} value={option}>
                          {DOC_KINDS[option].label}
                        </option>
                      ))}
                    </select>
                  </Field>
                )}
                {locked ? (
                  <Field label="Customer" dense>
                    <TextInput value={text(editing?.['customer_name'])} readOnly />
                  </Field>
                ) : (
                  <Field label="Customer" dense required>
                    <RefPicker
                      entity="Customer"
                      value={draft.customerId}
                      onChange={(customerId) => {
                        set({ customerId });
                        model.requote(customerId);
                      }}
                      name="customer_id"
                      label="Customer"
                      required
                    />
                  </Field>
                )}
                {kind !== 'SalesOrder' && !locked && currencies.length > 1 && (
                  <Field
                    label="Currency"
                    dense
                    hint={
                      draft.currency !== currency
                        ? `Type the prices in ${draft.currency}: price lists are in ${currency}.`
                        : undefined
                    }
                  >
                    <select
                      className={cn(INPUT_CLS, 'erp-select')}
                      value={draft.currency}
                      onChange={(e) => {
                        set({ currency: e.target.value });
                        model.requote(draft.customerId, draft.lines, e.target.value === currency);
                      }}
                    >
                      {currencies.map((code) => (
                        <option key={code} value={code}>
                          {code}
                        </option>
                      ))}
                    </select>
                  </Field>
                )}
                {fields.map((field) => {
                  const value = draft.fields[field.key] ?? '';
                  const validity = field.key === 'valid_until';
                  return (
                    <div
                      key={field.key}
                      className={
                        validity || field.type === 'longtext' ? 'sm:col-span-2' : undefined
                      }
                    >
                      <Field label={field.label} dense hint={field.hint}>
                        <FieldInput
                          field={field}
                          value={value}
                          onChange={(next) => changeField(field.key, next)}
                        />
                      </Field>
                      {validity && (
                        <QuotationValidity
                          value={value}
                          editing={editing !== null}
                          onChange={(day) => changeField(field.key, day)}
                        />
                      )}
                    </div>
                  );
                })}
              </ErpSection>
              {!editing && <CustomFieldInputs custom={custom} />}
              <ComposerLines
                model={model}
                requiresProduct={hasProductLines(kind)}
                locked={locked}
                money={money}
              />
            </ErpStack>

            <ErpSection
              id="summary-totals"
              title="Summary and totals"
              collapsible={false}
              padded
              landmark
              className="lg:sticky lg:top-0"
              bodyClassName={cn(chromeText.sm, 'flex flex-col gap-3')}
            >
              {!locked && (
                <Field label="Discount amount" dense hint="Taken off the line subtotal.">
                  <TextInput
                    type="number"
                    inputMode="decimal"
                    min="0"
                    max={subtotal}
                    step="any"
                    value={draft.discount}
                    onChange={(e) => set({ discount: e.target.value })}
                  />
                </Field>
              )}
              <Field label="Notes" dense>
                <TextArea
                  rows={3}
                  placeholder="Deliver to the rear entrance before noon."
                  value={draft.notes}
                  onChange={(e) => set({ notes: e.target.value })}
                />
              </Field>
              <DocumentTextTemplates value={draft.notes} onChange={(notes) => set({ notes })} />
              <dl
                className={cn(chromeText.xs, 'm-0 flex flex-col gap-1 border-t border-edge pt-3')}
              >
                <TotalRow label="Line subtotal" value={money(subtotal)} />
                {discount > 0 && <TotalRow label="Discount" value={`−${money(discount)}`} />}
                {discount > 0 && discount <= subtotal && (
                  <TotalRow label="Before tax" value={money(subtotal - discount)} />
                )}
              </dl>
              <p className={cn(chromeText.xs, 'text-ink3')}>
                Tax and the final total are calculated when you save.
              </p>
              <Btn
                type="submit"
                variant="primary"
                loading={saving}
                disabled={blocked}
                aria-describedby={reason ? reasonId : undefined}
              >
                {editing ? `Save ${noun}` : `Create ${noun}`}
              </Btn>
              {reason && (
                <p id={reasonId} className={cn(chromeText.xs, 'text-ink3')}>
                  {reason}
                </p>
              )}
            </ErpSection>
          </ErpColumns>
        </fieldset>
      </form>
      <PendingChangesBar
        count={dirty ? 1 : 0}
        message={
          reason === null
            ? `${editing ? 'Changed' : 'Draft'} ${noun} ready`
            : 'Unsaved draft changes'
        }
        saveLabel={editing ? 'Save' : 'Submit'}
        discardLabel="Reset"
        isSaving={saving}
        saveDisabled={blocked}
        onDiscard={() => {
          model.resetQuotes();
          setDraft(start);
          setLaid(null);
          custom.reset();
          setError(null);
        }}
        onSave={() => {
          formRef.current?.requestSubmit();
        }}
      />
    </>
  );
}
