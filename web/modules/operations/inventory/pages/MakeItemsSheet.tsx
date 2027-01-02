import { useEffect, useRef, useState, type FormEvent } from 'react';
import { Btn, chromeText, cn, Field, Skeleton, TextInput, useToast } from '@linearbits/sdk/ui';
import { formatMoney, formatQuantity } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { ErpFormError, focusFirstInvalid } from '@erp/components/ErpFormError';
import { ErpStack } from '@erp/components/PageKit';
import { Sheet } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { refreshStock } from '../lib/fields';
import {
  makeCost,
  makeProblem,
  partKey,
  partNeeds,
  readMakePlan,
  type MadeItems,
  type MakeableItem,
  type MakePlan,
  type MakeProblem,
  type PartNeed,
} from '../lib/makeItems';
import { BatchInput, parseSerials, SerialEntry, SerialSelect } from './tracking';

function PartsNeeded({
  needs,
  currency,
}: {
  readonly needs: readonly PartNeed[];
  readonly currency: string | undefined;
}) {
  const costs = needs.every((need) => need.part.unit_cost !== undefined);
  return (
    <table className={cn(chromeText.sm, 'w-full border-collapse text-start')}>
      <caption className="sr-only">Parts this takes from stock</caption>
      <thead>
        <tr className={cn(chromeText.xs, 'text-ink3')}>
          <th scope="col" className="py-1 pe-2 text-start font-medium">
            Part
          </th>
          <th scope="col" className="erp-num py-1 pe-2 font-medium">
            Needed
          </th>
          <th scope="col" className="erp-num py-1 pe-2 font-medium">
            In stock
          </th>
          {costs && (
            <th scope="col" className="erp-num py-1 font-medium">
              Cost
            </th>
          )}
        </tr>
      </thead>
      <tbody>
        {needs.map(({ part, needed, short }) => (
          <tr key={partKey(part)} className="border-t border-edge">
            <td className="py-1.5 pe-2">
              <span className="block text-ink">{part.name}</span>
              {short > 0 && (
                <span className={cn(chromeText.xs, 'text-warn')}>
                  {`${formatQuantity(short)} more needed`}
                </span>
              )}
              {short === 0 && part.tracks_batches && !part.tracks_serials && (
                <span className={cn(chromeText.xs, 'text-ink3')}>
                  Taken from the batch that expires first
                </span>
              )}
            </td>
            <td className="erp-num py-1.5 pe-2">{formatQuantity(needed)}</td>
            <td className={cn('erp-num py-1.5 pe-2', short > 0 && 'text-warn')}>
              {formatQuantity(part.on_hand)}
            </td>
            {costs && (
              <td className="erp-num py-1.5">
                {formatMoney(needed * (part.unit_cost ?? 0), currency)}
              </td>
            )}
          </tr>
        ))}
      </tbody>
    </table>
  );
}

function MakeForm({
  item,
  plan,
  ready,
  disabled,
  warehouseId,
  currency,
  formId,
  onSaving,
  onDirty,
  onMade,
}: {
  readonly item: MakeableItem;
  readonly plan: MakePlan;
  readonly ready: boolean;
  readonly disabled: boolean;
  readonly warehouseId: string;
  readonly currency: string | undefined;
  readonly formId: string;
  readonly onSaving: (saving: boolean) => void;
  readonly onDirty: (dirty: boolean) => void;
  readonly onMade: () => void;
}) {
  const toast = useToast();
  const [quantity, setQuantity] = useState('1');
  const [serialText, setSerialText] = useState('');
  const [batch, setBatch] = useState('');
  const [expiry, setExpiry] = useState('');
  const [note, setNote] = useState('');
  const [partSerials, setPartSerials] = useState<Readonly<Record<string, readonly string[]>>>({});
  const [problem, setProblem] = useState<MakeProblem | null>(null);
  const [tries, setTries] = useState(0);
  const saving = useRef(false);
  const attempt = useRef(crypto.randomUUID());
  const formRef = useRef<HTMLFormElement>(null);
  const count = Number(quantity);
  const needs = partNeeds(plan, Number.isFinite(count) && count > 0 ? count : 0);
  const cost = makeCost(needs);
  const serials = parseSerials(serialText);

  useEffect(() => {
    if (tries > 0) focusFirstInvalid(formRef.current);
  }, [tries]);
  const change = (apply: () => void) => {
    apply();
    setProblem(null);
    onDirty(true);
  };
  const errorOf = (field: MakeProblem['field']) =>
    problem?.field === field ? problem?.message : undefined;

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (saving.current || !ready) return;
    const found = makeProblem(plan, { quantity, serials, batch, partSerials });
    setProblem(found);
    if (found) {
      setTries((n) => n + 1);
      return;
    }
    saving.current = true;
    onSaving(true);
    try {
      const made = await callErpFunction<MadeItems>('makeItems', {
        id: attempt.current,
        product_id: item.product_id,
        variant_id: item.variant_id,
        warehouse_id: warehouseId,
        quantity: count,
        notes: note.trim(),
        ...(plan.tracks_serials ? { serial_numbers: serials } : {}),
        ...(plan.tracks_batches ? { batch_number: batch.trim(), expiry_date: expiry } : {}),
        parts: plan.parts
          .filter((part) => part.tracks_serials)
          .map((part) => ({
            product_id: part.product_id,
            variant_id: part.variant_id,
            serial_numbers: partSerials[partKey(part)] ?? [],
          })),
      });
      toast.push(`Made ${formatQuantity(made.quantity)} ${made.name} (${made.number})`, 'success');
      refreshStock();
      invalidateErpResources('entity:Product:');
      onMade();
    } catch (err) {
      setProblem({
        message: err instanceof Error && err.message ? err.message : 'The items were not made.',
      });
    } finally {
      saving.current = false;
      onSaving(false);
    }
  };

  return (
    <ErpStack as="form" id={formId} ref={formRef} noValidate onSubmit={(e) => void submit(e)}>
      {problem && !problem.field && <ErpFormError>{problem.message}</ErpFormError>}
      <fieldset disabled={disabled} className="m-0 flex min-w-0 flex-col gap-4 border-0 p-0">
        <Field
          label={
            plan.unit_of_measure ? `How many to make (${plan.unit_of_measure})` : 'How many to make'
          }
          required
          hint={`The parts here are enough for ${formatQuantity(plan.can_make)}.`}
          error={errorOf('quantity')}
        >
          <TextInput
            type="number"
            min={0}
            step="any"
            inputMode="decimal"
            autoFocus
            required
            className="max-w-40"
            value={quantity}
            onChange={(e) => change(() => setQuantity(e.target.value))}
          />
        </Field>
        <Btn
          type="button"
          variant="quiet"
          className="self-start"
          disabled={!ready || plan.can_make <= 0}
          onClick={() =>
            change(() => {
              setQuantity(String(plan.can_make));
              setPartSerials({});
              setSerialText('');
            })
          }
        >
          Use maximum ({formatQuantity(plan.can_make)})
        </Btn>
        <PartsNeeded needs={needs} currency={currency} />
        {cost !== null && count > 0 && (
          <p className={cn(chromeText.sm, 'text-ink2')} aria-live="polite">
            {`Each one comes into stock at ${formatMoney(cost / count, currency)}, ${formatMoney(cost, currency)} in all.`}
          </p>
        )}
        {plan.parts
          .filter((part) => part.tracks_serials)
          .map((part) => (
            <div key={partKey(part)} className="flex flex-col gap-1">
              <p className={cn(chromeText.sm, 'font-medium text-ink')}>{part.name}</p>
              <SerialSelect
                productId={part.product_id}
                variantId={part.variant_id}
                warehouseId={warehouseId}
                selected={partSerials[partKey(part)] ?? []}
                onChange={(chosen) =>
                  change(() => setPartSerials((all) => ({ ...all, [partKey(part)]: chosen })))
                }
              />
            </div>
          ))}
        {plan.tracks_serials && (
          <SerialEntry
            value={serialText}
            error={errorOf('serials')}
            onChange={(value) => change(() => setSerialText(value))}
          />
        )}
        {plan.tracks_batches && (
          <BatchInput
            productId={item.product_id}
            incoming
            value={batch}
            expiry={expiry}
            error={errorOf('batch')}
            onChange={(value) => change(() => setBatch(value))}
            onExpiryChange={(value) => change(() => setExpiry(value))}
          />
        )}
        <Field label="Note">
          <TextInput
            placeholder="Morning batch"
            value={note}
            maxLength={500}
            onChange={(e) => change(() => setNote(e.target.value))}
          />
        </Field>
      </fieldset>
    </ErpStack>
  );
}

/** Makes a quantity of one item from its parts. */
export function MakeItemsSheet({
  item,
  warehouseId,
  currency,
  onClose,
  onMade,
}: {
  readonly item: MakeableItem;
  readonly warehouseId: string;
  readonly currency: string | undefined;
  readonly onClose: () => void;
  readonly onMade: () => void;
}) {
  const formId = 'make-items';
  const [saving, setSaving] = useState(false);
  const [dirty, setDirty] = useState(false);
  const { guard, prompt } = useUnsavedChanges(dirty);
  const plan = useReviewResource(
    `entity:StockLevel:make-plan:${warehouseId}:${partKey(item)}`,
    (signal) => readMakePlan(item, warehouseId, signal),
  );
  const planError = plan.lastError ?? plan.error;
  const ready = !plan.loading && !planError && Boolean(plan.data);
  return (
    <>
      <Sheet
        size="lg"
        open
        busy={saving}
        onClose={() => {
          if (!saving) guard(onClose);
        }}
        title={`Make ${item.name}`}
        footer={
          <>
            <Btn variant="quiet" onClick={() => guard(onClose)} disabled={saving}>
              Cancel
            </Btn>
            <Btn variant="primary" type="submit" form={formId} loading={saving} disabled={!ready}>
              Make
            </Btn>
          </>
        }
      >
        {planError && (
          <LoadFailed what="its parts" error={planError} onRetry={plan.reload} retryLabel="Retry" />
        )}
        {plan.data ? (
          <MakeForm
            ready={ready}
            disabled={saving}
            item={item}
            plan={plan.data}
            warehouseId={warehouseId}
            currency={currency}
            formId={formId}
            onSaving={setSaving}
            onDirty={setDirty}
            onMade={onMade}
          />
        ) : !planError ? (
          <Skeleton className="h-40" ariaLabel="Loading its parts" />
        ) : null}
      </Sheet>
      {prompt}
    </>
  );
}
