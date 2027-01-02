import { useEffect, useId, useRef, useState, type FormEvent } from 'react';
import { PlusIcon, XIcon } from 'lucide-react';
import { Btn, chromeText, cn, Field, INPUT_CLS, TextInput, useToast } from '@linearbits/sdk/ui';
import { NO_PICKS, resolvePicks } from '@erp/kit/trackingPicks';
import { callErpFunction } from '@erp-platform/api/client';
import { ErpFormError, focusFirstInvalid } from '@erp/components/ErpFormError';
import { TrackingPicker } from '@erp/components/SellableTracking';
import { Sheet } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import {
  addedPart,
  checkReceive,
  returnQuantity,
  startReceive,
  unitsOf,
  type PartDraft,
  type PartError,
  type ReceiveDraft,
  type RequestItem,
  type SourceLine,
} from '../lib/returnRequest';
import { RMA_CONDITIONS, RMA_DISPOSITIONS } from '../lib/statuses';
import { errorText } from './shared';

/**
 * What arrived of an approved request: how much of each item, in what
 * condition, and where it goes. An item that came back in two conditions is
 * split in parts. Saved again until the request is settled.
 */
export function ReceiveSheet({
  id,
  title,
  items,
  source,
  onClose,
  onSaved,
}: {
  readonly id: string;
  readonly title: string;
  readonly items: readonly RequestItem[];
  /** The lines of the sale or invoice, once linked: they name the serial numbers and batches. */
  readonly source: readonly SourceLine[] | undefined;
  readonly onClose: () => void;
  readonly onSaved: () => void;
}) {
  const toast = useToast();
  const formId = useId();
  const formRef = useRef<HTMLFormElement>(null);
  const [initial] = useState<ReceiveDraft>(() => startReceive(items));
  const [draft, setDraft] = useState(initial);
  const touched = draft !== initial;
  const [attempt, setAttempt] = useState(0);
  const [serverError, setServerError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const { guard, prompt } = useUnsavedChanges(touched && !busy, {
    body: 'What arrived has not been saved.',
  });
  const check = checkReceive(items, draft, source);
  const wrong = Object.keys(check.errors).length > 0 || Object.keys(check.itemErrors).length > 0;
  const undone = check.arrived === 0 && items.every((item) => item.received.length === 0);
  const shown = attempt > 0;

  useEffect(() => {
    if (attempt > 0) focusFirstInvalid(formRef.current);
  }, [attempt]);

  const setParts = (itemId: string, parts: readonly PartDraft[]) => {
    setDraft((now) => ({ ...now, [itemId]: parts }));
    setServerError(null);
  };

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (busy) return;
    if (wrong || undone) {
      setAttempt((n) => n + 1);
      return;
    }
    setBusy(true);
    setServerError(null);
    try {
      await callErpFunction('receiveRmaRequest', { id, lines: check.lines });
      toast.push(
        check.arrived > 0
          ? `${returnQuantity(check.arrived)} recorded as arrived`
          : 'Nothing is recorded as arrived any more',
        'success',
      );
      onSaved();
    } catch (err) {
      setServerError(errorText(err, 'What arrived was not saved. Try again.'));
      setAttempt((n) => n + 1);
    } finally {
      setBusy(false);
    }
  };
  const close = () => {
    if (!busy) guard(onClose);
  };

  return (
    <>
      <Sheet
        size="lg"
        open
        onClose={close}
        title="What arrived"
        subtitle={title}
        footer={
          <>
            <Btn variant="quiet" disabled={busy} onClick={close}>
              Cancel
            </Btn>
            <Btn type="submit" form={formId} variant="primary" loading={busy}>
              Save what arrived
            </Btn>
          </>
        }
      >
        <form
          id={formId}
          ref={formRef}
          noValidate
          onSubmit={(event) => void submit(event)}
          className="flex flex-col gap-3"
        >
          {serverError && <ErpFormError>{serverError}</ErpFormError>}
          {shown && undone && <ErpFormError>Enter how much of an item arrived.</ErpFormError>}
          <p className={cn(chromeText.sm, 'text-ink2')}>
            Stock and money move when the request is settled, so this can still be corrected.
          </p>
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span role="status" className={cn(chromeText.sm, 'text-ink2 tabular-nums')}>
              {returnQuantity(check.arrived)} of{' '}
              {returnQuantity(items.reduce((sum, item) => sum + item.quantity, 0))} units received
            </span>
            <Btn
              variant="quiet"
              size="sm"
              disabled={!touched || busy}
              onClick={() => {
                setDraft(initial);
                setAttempt(0);
                setServerError(null);
              }}
            >
              Reset changes
            </Btn>
          </div>
          <fieldset disabled={busy} className="m-0 min-w-0 border-0 p-0">
            <ul aria-label="Items" className="m-0 flex list-none flex-col gap-2 p-0">
              {items.map((item) => {
                const parts = draft[item.id] ?? [];
                const remaining = check.remaining[item.id] ?? 0;
                const first = parts[0];
                return (
                  <li key={item.id} className="rounded-[var(--radius)] border border-edge p-2.5">
                    <div className="flex items-baseline justify-between gap-2">
                      <p className={cn(chromeText.sm, 'min-w-0 truncate font-medium text-ink')}>
                        {item.name}
                      </p>
                      <p className={cn(chromeText.xs, 'shrink-0 text-ink3 tabular-nums')}>
                        {returnQuantity(item.quantity)} approved
                        {remaining > 0 && ` · ${returnQuantity(remaining)} outstanding`}
                      </p>
                    </div>
                    {shown && check.itemErrors[item.id] && (
                      <p role="alert" className={cn(chromeText.xs, 'mt-1 text-bad')}>
                        {check.itemErrors[item.id]}
                      </p>
                    )}
                    {parts.map((part, index) => (
                      <PartRow
                        key={part.key}
                        item={item}
                        index={index}
                        only={parts.length === 1}
                        part={part}
                        sourceLine={
                          item.sourceLine === null
                            ? undefined
                            : source?.find((line) => line.line === item.sourceLine)
                        }
                        error={shown ? check.errors[`${item.id}:${part.key}`] : undefined}
                        onChange={(next) =>
                          setParts(
                            item.id,
                            parts.map((p) => (p.key === next.key ? next : p)),
                          )
                        }
                        onRemove={() =>
                          setParts(
                            item.id,
                            parts.filter((p) => p.key !== part.key),
                          )
                        }
                      />
                    ))}
                    <div className="mt-2 flex flex-wrap gap-2">
                      {first && parts.length === 1 && remaining > 0 && (
                        <Btn
                          size="xs"
                          variant="quiet"
                          disabled={busy}
                          onClick={() =>
                            setParts(item.id, [{ ...first, quantity: String(item.quantity) }])
                          }
                        >
                          Receive all
                        </Btn>
                      )}
                      {first && remaining < item.quantity && (
                        <Btn
                          size="xs"
                          variant="quiet"
                          disabled={busy}
                          onClick={() =>
                            setParts(item.id, [{ ...first, quantity: '', picks: NO_PICKS }])
                          }
                        >
                          None arrived
                        </Btn>
                      )}
                      <Btn
                        size="xs"
                        variant="quiet"
                        disabled={busy || remaining <= 0}
                        icon={<PlusIcon aria-hidden="true" className="size-3.5" />}
                        aria-label={`Add a part of ${item.name} in another condition`}
                        onClick={() => setParts(item.id, [...parts, addedPart(item, parts)])}
                      >
                        Some came in another condition
                      </Btn>
                    </div>
                  </li>
                );
              })}
            </ul>
          </fieldset>
        </form>
      </Sheet>
      {prompt}
    </>
  );
}

function PartRow({
  item,
  index,
  only,
  part,
  sourceLine,
  error,
  onChange,
  onRemove,
}: {
  readonly item: RequestItem;
  readonly index: number;
  readonly only: boolean;
  readonly part: PartDraft;
  readonly sourceLine: SourceLine | undefined;
  readonly error: PartError | undefined;
  readonly onChange: (next: PartDraft) => void;
  readonly onRemove: () => void;
}) {
  const units = unitsOf(sourceLine);
  const quantity = Number(part.quantity) || 0;
  const name = only ? item.name : `${item.name}, part ${index + 1}`;
  return (
    <div className="mt-2 border-t border-edge pt-2 first-of-type:border-t-0">
      <div className="grid grid-cols-2 gap-2 sm:grid-cols-[6rem_1fr_1fr_auto] sm:items-start">
        <Field dense label="Quantity" error={error?.quantity}>
          <TextInput
            inputMode="decimal"
            autoComplete="off"
            aria-label={`Quantity that arrived, ${name}`}
            value={part.quantity}
            onChange={(e) => onChange({ ...part, quantity: e.target.value })}
          />
        </Field>
        <Field dense label="Condition">
          <select
            className={cn(INPUT_CLS, 'erp-select')}
            aria-label={`Condition, ${name}`}
            value={part.condition}
            onChange={(e) => onChange({ ...part, condition: e.target.value })}
          >
            {RMA_CONDITIONS.map((option) => (
              <option key={option.value} value={option.value}>
                {option.label}
              </option>
            ))}
          </select>
        </Field>
        <Field dense label="Where it goes">
          <select
            className={cn(INPUT_CLS, 'erp-select')}
            aria-label={`Where it goes, ${name}`}
            value={part.disposition}
            onChange={(e) => onChange({ ...part, disposition: e.target.value })}
          >
            {RMA_DISPOSITIONS.map((option) => (
              <option key={option.value} value={option.value}>
                {option.label}
              </option>
            ))}
          </select>
        </Field>
        {!only && (
          <Btn
            size="xs"
            variant="quiet"
            className="self-end justify-self-end sm:mt-5"
            aria-label={`Remove ${name}`}
            icon={<XIcon aria-hidden="true" className="size-3.5" />}
            onClick={onRemove}
          >
            Remove
          </Btn>
        )}
      </div>
      {units && quantity > 0 && (
        <TrackingPicker
          name={name}
          options={units}
          quantity={quantity}
          picks={part.picks}
          chosen={resolvePicks(units, part.picks, quantity, 'certain')}
          error={error?.units}
          onChange={(picks) => onChange({ ...part, picks })}
        />
      )}
    </div>
  );
}
