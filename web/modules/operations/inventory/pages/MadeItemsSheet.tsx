import { useId, useState, type FormEvent } from 'react';
import { Btn, chromeText, cn, Field, TextInput, useToast } from '@linearbits/sdk/ui';
import { formatDate, formatDateTime, formatMoney, formatQuantity } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpStack } from '@erp/components/PageKit';
import { Sheet } from '@erp/components/Sheet';
import { Timestamp } from '@erp/components/Timestamp';
import { refreshStock } from '../lib/fields';
import { partKey, takenFrom, type MadeItems } from '../lib/makeItems';

function UndoForm({
  made,
  reason,
  onReason,
  onKeep,
  onBusy,
  onDone,
}: {
  readonly made: MadeItems;
  readonly reason: string;
  readonly onReason: (reason: string) => void;
  readonly onKeep: () => void;
  readonly onBusy: (busy: boolean) => void;
  readonly onDone: () => void;
}) {
  const toast = useToast();
  const errorId = useId();
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (saving) return;
    if (!reason.trim()) {
      setError('Say why this is undone.');
      return;
    }
    setSaving(true);
    onBusy(true);
    setError(null);
    try {
      await callErpFunction('undoMadeItems', {
        id: made.id,
        warehouse_id: made.warehouse_id,
        reason: reason.trim(),
      });
      toast.push(`${made.number} undone: the parts are back in stock`, 'success');
      refreshStock();
      invalidateErpResources('entity:Product:');
      onDone();
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : 'It was not undone.');
      setSaving(false);
    } finally {
      onBusy(false);
    }
  };

  return (
    <form
      aria-label={`Undo ${made.number}`}
      className="flex flex-col gap-3 rounded-[var(--radius)] border border-edge p-3"
      onSubmit={(e) => void submit(e)}
    >
      <p className={cn(chromeText.sm, 'text-ink2')}>
        {`The ${formatQuantity(made.quantity)} ${made.name} leave stock and their parts come back. All of them must still be in ${made.warehouse_name || 'the warehouse'}.`}
      </p>
      {error && <ErpFormError id={errorId}>{error}</ErpFormError>}
      <Field label="Reason" required>
        <TextInput
          placeholder="Made in the wrong size."
          autoFocus
          value={reason}
          maxLength={200}
          aria-invalid={(error !== null && !reason.trim()) || undefined}
          aria-describedby={error ? errorId : undefined}
          onChange={(e) => onReason(e.target.value)}
        />
      </Field>
      <div className="flex justify-end gap-2">
        <Btn variant="quiet" onClick={onKeep} disabled={saving}>
          Keep it
        </Btn>
        <Btn variant="danger" type="submit" loading={saving}>
          Undo
        </Btn>
      </div>
    </form>
  );
}

/** One time items were made: what they took, and the way to undo it. */
export function MadeItemsSheet({
  made,
  canUndo,
  currency,
  onClose,
}: {
  readonly made: MadeItems | null;
  readonly canUndo: boolean;
  readonly currency: string | undefined;
  readonly onClose: () => void;
}) {
  const [undoing, setUndoing] = useState(false);
  const [reason, setReason] = useState('');
  const [busy, setBusy] = useState(false);
  const money = (value: number) => formatMoney(value, currency);
  const facts: readonly (readonly [string, string])[] = made
    ? [
        ['Made', `${formatQuantity(made.quantity)} ${made.name}`],
        ['Warehouse', made.warehouse_name],
        [
          'Cost',
          made.total_cost !== undefined && made.unit_cost !== undefined
            ? `${money(made.total_cost)} (${money(made.unit_cost)} each)`
            : '',
        ],
        ['Serial numbers', made.serial_numbers.join(', ')],
        [
          'Batch',
          made.expiry_date
            ? `${made.batch_number}, expires ${formatDate(made.expiry_date)}`
            : made.batch_number,
        ],
        ['Note', made.notes],
      ]
    : [];
  return (
    <Sheet
      open={made !== null}
      onClose={onClose}
      dirty={undoing && reason.trim() !== ''}
      busy={busy}
      title={made?.number ?? 'Made items'}
      subtitle={made ? formatDateTime(made.made_at) : undefined}
      footer={
        made?.status === 'made' && canUndo && !undoing ? (
          <Btn variant="quiet" onClick={() => setUndoing(true)}>
            Undo
          </Btn>
        ) : undefined
      }
    >
      {made && (
        <ErpStack>
          {made.status === 'undone' && (
            <p
              className={cn(chromeText.sm, 'rounded-[var(--radius)] bg-warnbg px-3 py-2 text-warn')}
            >
              Undone {made.undone_at && <Timestamp value={made.undone_at} show="datetime" />}
              {made.undo_reason && `: ${made.undo_reason}`}
            </p>
          )}
          {undoing && (
            <UndoForm
              made={made}
              onBusy={setBusy}
              reason={reason}
              onReason={setReason}
              onKeep={() => {
                setUndoing(false);
                setReason('');
              }}
              onDone={onClose}
            />
          )}
          <dl className={cn(chromeText.sm, 'm-0 grid grid-cols-[auto_1fr] gap-x-4 gap-y-1.5')}>
            {facts
              .filter(([, value]) => value)
              .map(([label, value]) => (
                <div key={label} className="contents">
                  <dt className="text-ink3">{label}</dt>
                  <dd className="m-0 break-words text-ink">{value}</dd>
                </div>
              ))}
          </dl>
          <table className={cn(chromeText.sm, 'w-full border-collapse text-start')}>
            <caption className={cn(chromeText.sm, 'pb-1 text-start font-medium text-ink')}>
              {made.status === 'undone' ? 'Parts it had used' : 'Parts it used'}
            </caption>
            <thead>
              <tr className={cn(chromeText.xs, 'text-ink3')}>
                <th scope="col" className="py-1 pe-2 text-start font-medium">
                  Part
                </th>
                <th scope="col" className="erp-num py-1 font-medium">
                  Used
                </th>
              </tr>
            </thead>
            <tbody>
              {made.parts.map((part) => (
                <tr key={partKey(part)} className="border-t border-edge">
                  <td className="py-1.5 pe-2">
                    <span className="block text-ink">{part.name}</span>
                    {takenFrom(part) && (
                      <span className={cn(chromeText.xs, 'break-words text-ink3')}>
                        {takenFrom(part)}
                      </span>
                    )}
                  </td>
                  <td className="erp-num py-1.5">
                    {formatQuantity(part.quantity)}
                    {part.unit_cost !== undefined && (
                      <span className={cn(chromeText.xs, 'block text-ink3')}>
                        {`${money(part.unit_cost)} each`}
                      </span>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </ErpStack>
      )}
    </Sheet>
  );
}
