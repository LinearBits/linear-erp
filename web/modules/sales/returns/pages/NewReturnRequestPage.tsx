import { useEffect, useId, useRef, useState, type FormEvent } from 'react';
import { useNavigate } from 'react-router-dom';
import { PackageXIcon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  EmptyState,
  Field,
  INPUT_CLS,
  Sheet,
  SheetCancel,
  Skeleton,
  TextArea,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { countOf, formatMoney } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpFormError, focusFirstInvalid } from '@erp/components/ErpFormError';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed, SearchField } from '@erp/components/HubParts';
import { ErpSection, ErpStack, ErpSwitch } from '@erp/components/PageKit';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { requestPath } from '../lib/actions';
import { RETURN_REASON_OPTIONS } from '../lib/formChoices';
import {
  askedLines,
  matchesSourceLine,
  returnQuantity,
  type AskDraft,
  type ReturnSource,
  type SourceLine,
} from '../lib/returnRequest';
import { RMA_CONDITIONS, RMA_PRIORITIES } from '../lib/statuses';
import { errorText } from '../components/shared';
import { SourcePicker, sourcePayload, type PickedSource } from '../components/SourcePicker';

const NOTHING: AskDraft = { quantity: '', condition: 'opened' };

/**
 * `/erp/returns/new?invoice=<id>|sale=<id>`: a return request for goods of one
 * invoice or till sale, with what is still left to return of each line.
 */
export default function NewReturnRequestPage() {
  const navigate = useNavigate();
  const [invoice, setInvoice] = useQueryParam('invoice', '');
  const [sale, setSale] = useQueryParam('sale', '');
  const [kind, setKind] = useState<PickedSource['kind']>(sale ? 'sale' : 'invoice');
  const picked: PickedSource = { kind, id: kind === 'sale' ? sale : invoice };
  const source = useErpResource(
    picked.id ? `entity:RmaRequest:source:new:${picked.kind}:${picked.id}` : null,
    (signal) => callErpFunction<ReturnSource>('getRmaSource', sourcePayload(picked), signal),
  );
  const pick = (next: PickedSource) => {
    setKind(next.kind);
    setInvoice(next.kind === 'invoice' ? next.id : '');
    setSale(next.kind === 'sale' ? next.id : '');
  };
  const back = () => void navigate(erpModulePath('returns', 'rma-requests'));

  return (
    <ErpPage
      size="default"
      icon={PackageXIcon}
      eyebrow="Returns"
      title="New RMA request"
      description="Which goods come back, and why. Once approved, record what arrived and settle it."
      actions={
        <ButtonLink to={`${erpModulePath('returns', 'rma-requests')}?new=1`} variant="quiet">
          Write one without a sale
        </ButtonLink>
      }
    >
      <Sheet
        open
        size="lg"
        title="New RMA request"
        subtitle="Which goods come back, and why. Once approved, record what arrived and settle it."
        leading={
          <span aria-hidden="true" className="erp-chip size-8 text-accent">
            <PackageXIcon className="size-4" strokeWidth={1.6} />
          </span>
        }
        headerActions={
          <ButtonLink
            size="sm"
            variant="quiet"
            to={`${erpModulePath('returns', 'rma-requests')}?new=1`}
          >
            Without a sale
          </ButtonLink>
        }
        onClose={back}
        footer={source.data ? undefined : <SheetCancel />}
      >
        <ErpStack>
          <ErpSection title="What it was bought on" padded collapsible={false}>
            <SourcePicker value={picked} onChange={pick} />
          </ErpSection>
          {picked.id && source.error && !source.data && (
            <LoadFailed
              title="Could not read what can come back."
              error={source.error}
              onRetry={source.reload}
            />
          )}
          {picked.id && !source.data && !source.error && (
            <Skeleton className="h-48" ariaLabel="Loading what can come back" />
          )}
          {source.data && (
            <RequestForm key={`${picked.kind}:${picked.id}`} source={source.data} picked={picked} />
          )}
        </ErpStack>
      </Sheet>
    </ErpPage>
  );
}

function RequestForm({
  source,
  picked,
}: {
  readonly source: ReturnSource;
  readonly picked: PickedSource;
}) {
  const navigate = useNavigate();
  const toast = useToast();
  const formRef = useRef<HTMLFormElement>(null);
  // A save whose answer was lost is found again under the same id.
  const [id] = useState(() => crypto.randomUUID());
  const [drafts, setDrafts] = useState<Readonly<Record<number, AskDraft>>>({});
  const [search, setSearch] = useState('');
  const [requestedOnly, setRequestedOnly] = useState(false);
  const [reason, setReason] = useState('');
  const reasonsId = useId();
  const [priority, setPriority] = useState('normal');
  const [details, setDetails] = useState('');
  const [attempt, setAttempt] = useState(0);
  const [serverError, setServerError] = useState<string | null>(null);
  const [busy, setBusy] = useState<'save' | 'submit' | null>(null);
  const [saved, setSaved] = useState(false);
  const dirty =
    Object.keys(drafts).length > 0 ||
    priority !== 'normal' ||
    reason.trim() !== '' ||
    details.trim() !== '';
  const { prompt } = useUnsavedChanges(dirty && !saved && busy === null, {
    body: 'This RMA request has not been saved.',
  });
  const lines = source.lines.filter((line) => line.product_id && line.returnable > 0);
  const { asked, errors } = askedLines(lines, drafts);
  const visible = lines.filter(
    (line) =>
      matchesSourceLine(line, search) &&
      (!requestedOnly || Boolean(drafts[line.line]?.quantity.trim()) || Boolean(errors[line.line])),
  );
  const blank = visible.filter((line) => !drafts[line.line]?.quantity.trim());
  const requested = asked.reduce((sum, line) => sum + line.quantity, 0);
  const clearFilters = () => {
    setSearch('');
    setRequestedOnly(false);
  };
  const fillBlanks = () => {
    setDrafts((current) => {
      const next = { ...current };
      for (const line of blank) {
        next[line.line] = {
          ...(current[line.line] ?? NOTHING),
          quantity: String(line.returnable),
        };
      }
      return next;
    });
    setServerError(null);
  };
  const shown = attempt > 0;

  useEffect(() => {
    if (attempt > 0) focusFirstInvalid(formRef.current);
  }, [attempt]);
  useEffect(() => {
    if (saved) void navigate(requestPath(id));
  }, [saved, navigate, id]);

  const setLine = (line: SourceLine, patch: Partial<AskDraft>) => {
    setDrafts((now) => ({
      ...now,
      [line.line]: { ...(now[line.line] ?? NOTHING), ...patch },
    }));
    setServerError(null);
  };

  const save = async (submit: boolean) => {
    if (busy) return;
    if (Object.keys(errors).length > 0 || asked.length === 0 || !reason.trim()) {
      clearFilters();
      setAttempt((n) => n + 1);
      return;
    }
    setBusy(submit ? 'submit' : 'save');
    setServerError(null);
    try {
      await callErpFunction('createRmaFromDocument', {
        id,
        ...sourcePayload(picked),
        reason: reason.trim(),
        priority,
        ...(details.trim() ? { description: details.trim() } : {}),
        lines: asked,
      });
      if (submit) {
        try {
          await callErpFunction('submitRmaRequest', { id });
          toast.push('RMA request submitted', 'success');
        } catch (err) {
          toast.push(
            `Saved as a draft. ${errorText(err, 'It could not be submitted yet.')}`,
            'error',
          );
        }
      } else toast.push('RMA request saved', 'success');
      invalidateErpResources('entity:RmaRequest:');
      setSaved(true);
    } catch (err) {
      setServerError(errorText(err, 'The request was not saved. Try again.'));
      setAttempt((n) => n + 1);
    } finally {
      setBusy(null);
    }
  };

  if (lines.length === 0)
    return (
      <EmptyState
        icon={<PackageXIcon />}
        title={`Nothing on ${source.number || 'this document'} is left to return`}
        hint="Its goods came back already, or are on another open request."
      />
    );

  return (
    <form
      ref={formRef}
      noValidate
      onSubmit={(event: FormEvent) => {
        event.preventDefault();
        void save(true);
      }}
      className="flex flex-col gap-4"
    >
      {serverError && <ErpFormError>{serverError}</ErpFormError>}
      {shown && asked.length === 0 && Object.keys(errors).length === 0 && (
        <ErpFormError>Enter how much of at least one item comes back.</ErpFormError>
      )}
      <ErpSection
        title="Goods"
        description={[source.number, source.customer_name].filter(Boolean).join(' · ')}
        padded
        collapsible={false}
      >
        {lines.length > 1 && (
          <div className="mb-3 flex flex-wrap items-center gap-2">
            <SearchField
              label="Find goods"
              placeholder="Item, SKU, serial or batch"
              value={search}
              onChange={setSearch}
              onClear={() => setSearch('')}
              autoComplete="off"
              className="min-w-40 flex-1"
            />
            <ErpSwitch label="Requested only" checked={requestedOnly} onChange={setRequestedOnly} />
            <Btn size="sm" disabled={!blank.length || busy !== null} onClick={fillBlanks}>
              Fill {countOf(blank.length, 'blank quantity', 'blank quantities')}
            </Btn>
          </div>
        )}
        <p role="status" className={cn(chromeText.sm, 'mb-2 text-ink2 tabular-nums')}>
          {countOf(asked.length, 'line')} requested · {returnQuantity(requested)} units
        </p>
        {visible.length === 0 && (
          <div className="flex flex-wrap items-center gap-2">
            <span>No matching goods.</span>
            <Btn variant="quiet" size="sm" onClick={clearFilters}>
              Show all goods
            </Btn>
          </div>
        )}
        <ul aria-label="Goods on it" className="m-0 flex list-none flex-col gap-2 p-0">
          {visible.map((line) => {
            const draft = drafts[line.line] ?? NOTHING;
            return (
              <li
                key={line.line}
                className="grid grid-cols-2 gap-2 rounded-[var(--radius)] border border-edge p-2.5 sm:grid-cols-[1fr_8rem_10rem] sm:items-start"
              >
                <div className="col-span-2 min-w-0 sm:col-span-1">
                  <p className={cn(chromeText.sm, 'break-words font-medium text-ink')}>
                    {line.name}
                  </p>
                  <p className={cn(chromeText.xs, 'text-ink3 tabular-nums')}>
                    {[
                      line.sku,
                      `${returnQuantity(line.sold)} sold at ${formatMoney(line.unit_price, source.currency)}`,
                    ]
                      .filter(Boolean)
                      .join(' · ')}
                  </p>
                </div>
                <Field
                  dense
                  label="Comes back"
                  hint={`Up to ${returnQuantity(line.returnable)}`}
                  error={shown ? errors[line.line] : undefined}
                >
                  <TextInput
                    inputMode="decimal"
                    autoComplete="off"
                    placeholder="0"
                    aria-label={`How many come back, ${line.name}`}
                    value={draft.quantity}
                    onChange={(e) => setLine(line, { quantity: e.target.value })}
                  />
                </Field>
                <Field dense label="Condition">
                  <select
                    className={cn(INPUT_CLS, 'erp-select')}
                    aria-label={`Condition, ${line.name}`}
                    value={draft.condition}
                    onChange={(e) => setLine(line, { condition: e.target.value })}
                  >
                    {RMA_CONDITIONS.map((option) => (
                      <option key={option.value} value={option.value}>
                        {option.label}
                      </option>
                    ))}
                  </select>
                </Field>
              </li>
            );
          })}
        </ul>
      </ErpSection>
      <ErpSection title="Why" padded collapsible={false}>
        <div className="grid gap-3 sm:grid-cols-[1fr_10rem]">
          <Field
            label="Reason"
            required
            error={shown && !reason.trim() ? 'Say why the goods come back.' : undefined}
          >
            <TextInput
              value={reason}
              maxLength={1000}
              list={reasonsId}
              placeholder="For example: arrived broken"
              onChange={(e) => {
                setReason(e.target.value);
                setServerError(null);
              }}
            />
          </Field>
          <datalist id={reasonsId}>
            {RETURN_REASON_OPTIONS.map((option) => (
              <option key={option.value} value={option.value} />
            ))}
          </datalist>
          <Field label="Priority">
            <select
              className={cn(INPUT_CLS, 'erp-select')}
              value={priority}
              onChange={(e) => setPriority(e.target.value)}
            >
              {RMA_PRIORITIES.map((option) => (
                <option key={option.value} value={option.value}>
                  {option.label}
                </option>
              ))}
            </select>
          </Field>
          <Field label="Details" className="sm:col-span-2">
            <TextArea
              rows={3}
              placeholder="The lid was cracked when the parcel was opened. Photos are attached."
              value={details}
              onChange={(e) => setDetails(e.target.value)}
            />
          </Field>
        </div>
      </ErpSection>
      <div className="flex flex-wrap justify-end gap-2">
        <Btn
          variant="ghost"
          loading={busy === 'save'}
          disabled={busy === 'submit'}
          onClick={() => void save(false)}
        >
          Save draft
        </Btn>
        <Btn type="submit" variant="primary" loading={busy === 'submit'} disabled={busy === 'save'}>
          Submit for approval
        </Btn>
      </div>
      {prompt}
    </form>
  );
}
