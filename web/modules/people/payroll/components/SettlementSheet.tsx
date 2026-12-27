import { useState } from 'react';
import { PlusIcon, Trash2Icon } from 'lucide-react';
import { Btn, chromeText, cn, Field, INPUT_CLS, TextArea, TextInput } from '@linearbits/sdk/ui';
import { callErpFunction } from '@erp-platform/api/client';
import { SaveSheet } from '@erp/components/SaveSheet';
import { currencyDecimals } from '../lib/liabilities';
import {
  settlementPayload,
  TYPED_LINES,
  typedLineProblem,
  typedLinesOf,
  type Settlement,
  type TypedLine,
  type TypedLineType,
} from '../lib/finalSettlement';

const TAX_LABEL: Readonly<Record<TypedLineType, string>> = {
  other_pay: 'Taxable',
  equipment: 'Take off before tax',
  other_deduction: 'Take off before tax',
};

/**
 * Works a settlement out and saves it to be approved. Leave and end of service
 * come from the employee's record and the company's settings; other pay,
 * equipment and deductions are typed here.
 */
export function SettlementSheet({
  employeeId,
  settlement,
  currency,
  onClose,
  onDone,
}: {
  readonly employeeId: string;
  /** The draft it replaces, if there is one. */
  readonly settlement: Settlement | null;
  readonly currency: string | undefined;
  readonly onClose: () => void;
  readonly onDone: () => void;
}) {
  const [initial] = useState(() => typedLinesOf(settlement));
  const [lines, setLines] = useState(initial);
  const [notes, setNotes] = useState(settlement?.notes ?? '');
  const [problems, setProblems] = useState<Readonly<Record<string, string>>>({});
  const [saving, setSaving] = useState(false);
  const change = (key: string, patch: Partial<TypedLine>) => {
    setLines((prior) => prior.map((line) => (line.key === key ? { ...line, ...patch } : line)));
    setProblems((prior) => ({ ...prior, [key]: '' }));
  };
  const add = () =>
    setLines((prior) => [
      ...prior,
      { key: crypto.randomUUID(), type: 'other_pay', name: '', amount: '', taxable: true },
    ]);
  return (
    <SaveSheet
      title={settlement ? 'Prepare again' : 'Prepare the settlement'}
      subtitle="Unused leave and end of service are worked out for you. Add what else is paid or taken off. Nothing is paid until someone else approves it."
      saveLabel="Save for approval"
      saved="Settlement saved. Someone else can approve it now."
      changed={lines !== initial || notes !== (settlement?.notes ?? '')}
      saving={saving}
      setSaving={setSaving}
      check={() => {
        const found = Object.fromEntries(
          lines.map((line) => [line.key, typedLineProblem(line, currency)]),
        );
        setProblems(found);
        return Object.values(found).every((problem) => problem === '');
      }}
      save={() =>
        callErpFunction('prepareFinalSettlement', settlementPayload(employeeId, lines, notes))
      }
      onClose={onClose}
      onDone={onDone}
    >
      {lines.map((line, index) => {
        const kind = TYPED_LINES.find((t) => t.value === line.type);
        return (
          <fieldset
            key={line.key}
            disabled={saving}
            className="flex flex-col gap-2 rounded-[var(--radius)] border border-edge p-3"
          >
            <legend className={cn(chromeText.xs, 'px-1 font-medium text-ink2')}>
              Line {index + 1}
            </legend>
            <div className="grid gap-2 sm:grid-cols-2">
              <Field label="Type">
                <select
                  className={INPUT_CLS}
                  value={line.type}
                  onChange={(e) => {
                    const type = TYPED_LINES.find((t) => t.value === e.target.value)?.value;
                    if (type) change(line.key, { type, taxable: type === 'other_pay' });
                  }}
                >
                  {TYPED_LINES.map((option) => (
                    <option key={option.value} value={option.value}>
                      {option.label}
                    </option>
                  ))}
                </select>
              </Field>
              <Field label="Amount" required>
                <TextInput
                  type="number"
                  inputMode="decimal"
                  min={0}
                  step={10 ** -currencyDecimals(currency)}
                  value={line.amount}
                  required
                  onChange={(e) => change(line.key, { amount: e.target.value })}
                />
              </Field>
            </div>
            <Field label="What it is" required error={problems[line.key] || undefined}>
              <TextInput
                value={line.name}
                placeholder={kind?.placeholder}
                maxLength={120}
                required
                onChange={(e) => change(line.key, { name: e.target.value })}
              />
            </Field>
            <div className="flex flex-wrap items-center justify-between gap-2">
              <label className={cn(chromeText.sm, 'flex items-center gap-2 text-ink2')}>
                <input
                  type="checkbox"
                  checked={line.taxable}
                  onChange={(e) => change(line.key, { taxable: e.target.checked })}
                />
                {TAX_LABEL[line.type]}
              </label>
              <Btn
                type="button"
                size="sm"
                variant="ghost"
                icon={<Trash2Icon className="size-3.5" />}
                aria-label={`Remove line ${index + 1}`}
                onClick={() => setLines((prior) => prior.filter((l) => l.key !== line.key))}
              >
                Remove
              </Btn>
            </div>
          </fieldset>
        );
      })}
      <Btn
        type="button"
        size="sm"
        variant="quiet"
        icon={<PlusIcon className="size-3.5" />}
        disabled={saving}
        onClick={add}
      >
        Add other pay, equipment or a deduction
      </Btn>
      <Field label="Notes" hint="Printed on the settlement.">
        <TextArea
          placeholder="The last week is paid with this settlement."
          value={notes}
          rows={3}
          maxLength={500}
          disabled={saving}
          onChange={(e) => setNotes(e.target.value)}
        />
      </Field>
    </SaveSheet>
  );
}
