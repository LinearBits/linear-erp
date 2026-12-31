import { useState } from 'react';
import { CopyIcon, PlusIcon, Trash2Icon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  Field,
  PillChoiceGroup,
  TextArea,
  TextInput,
} from '@linearbits/sdk/ui';
import { callErpFunction } from '@erp-platform/api/client';
import { formatMoney } from '@erp/kit/format';
import { ErpFormError } from '@erp/components/ErpFormError';
import { SaveSheet } from '@erp/components/SaveSheet';
import { currencyDecimals } from '../lib/liabilities';
import {
  adjustmentTotals,
  MAX_TYPED_LINES,
  settlementPayload,
  TYPED_LINES,
  typedLineProblem,
  typedLinesOf,
  type Settlement,
  type TypedLine,
  type TypedLineErrors,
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
  current,
  onClose,
  onDone,
}: {
  readonly employeeId: string;
  /** The draft it replaces, if there is one. */
  readonly settlement: Settlement | null;
  readonly currency: string | undefined;
  readonly current: boolean;
  readonly onClose: () => void;
  readonly onDone: () => void;
}) {
  const [initial] = useState(() => typedLinesOf(settlement));
  const version = JSON.stringify([
    settlement?.id,
    settlement?.preparedAt,
    settlement?.preparedBy,
    settlement?.status,
    settlement?.notes,
    settlement?.lines,
  ]);
  const [openedVersion] = useState(version);
  const stale = !current || version !== openedVersion;
  const [lines, setLines] = useState(initial);
  const [removed, setRemoved] = useState<{ line: TypedLine; index: number } | null>(null);
  const [notes, setNotes] = useState(settlement?.notes ?? '');
  const [problems, setProblems] = useState<Readonly<Record<string, TypedLineErrors>>>({});
  const [saving, setSaving] = useState(false);
  const totals = adjustmentTotals(lines, currency);
  const maximum = lines.length >= MAX_TYPED_LINES;
  const money = (amount: number) => formatMoney(amount, currency);
  const change = (key: string, patch: Partial<TypedLine>) => {
    setLines((prior) => prior.map((line) => (line.key === key ? { ...line, ...patch } : line)));
    setProblems((prior) => ({
      ...prior,
      [key]: {
        ...prior[key],
        ...('name' in patch ? { name: undefined } : {}),
        ...('amount' in patch ? { amount: undefined } : {}),
      },
    }));
  };
  const add = (copy?: TypedLine) => {
    if (maximum) return;
    const next: TypedLine = copy
      ? { ...copy, key: crypto.randomUUID() }
      : { key: crypto.randomUUID(), type: 'other_pay', name: '', amount: '', taxable: true };
    setLines((prior) =>
      copy ? prior.toSpliced(prior.indexOf(copy) + 1, 0, next) : [...prior, next],
    );
  };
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
        if (stale || lines.length > MAX_TYPED_LINES) return false;
        const found = Object.fromEntries(
          lines.map((line) => [line.key, typedLineProblem(line, currency)]),
        );
        setProblems(found);
        return Object.values(found).every((problem) => !problem.name && !problem.amount);
      }}
      save={() =>
        callErpFunction('prepareFinalSettlement', settlementPayload(employeeId, lines, notes))
      }
      onClose={onClose}
      onDone={onDone}
    >
      {stale && (
        <ErpFormError>
          The settlement changed or could not refresh. Reopen it before saving.
        </ErpFormError>
      )}
      {lines.length > 0 && totals && (
        <div role="status" className={cn(chromeText.sm, 'flex flex-wrap gap-3 text-ink2')}>
          <span>Other pay {money(totals.pay)}</span>
          <span>Deductions {money(totals.deductions)}</span>
          <span className="font-medium text-ink">
            Manual adjustments {money(totals.difference)}
          </span>
        </div>
      )}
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
            <div className="grid gap-2">
              <div className="flex flex-col gap-1">
                <span
                  id={`settlement-type-${line.key}`}
                  className={cn(chromeText.xs, 'font-medium text-ink2')}
                >
                  Type
                </span>
                <PillChoiceGroup
                  aria-labelledby={`settlement-type-${line.key}`}
                  value={line.type}
                  showIndicator={false}
                  onChange={(type) => change(line.key, { type, taxable: type === 'other_pay' })}
                  options={TYPED_LINES.map((option) => ({
                    value: option.value,
                    label: option.label,
                  }))}
                />
              </div>
              <Field label="Amount" required error={problems[line.key]?.amount}>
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
            <Field label="What it is" required error={problems[line.key]?.name}>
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
                disabled={maximum}
                icon={<CopyIcon className="size-3.5" />}
                aria-label={`Duplicate line ${index + 1}`}
                onClick={() => add(line)}
              >
                Duplicate
              </Btn>
              <Btn
                type="button"
                size="sm"
                variant="ghost"
                icon={<Trash2Icon className="size-3.5" />}
                aria-label={`Remove line ${index + 1}`}
                onClick={() => {
                  setRemoved({ line, index });
                  setLines((prior) => prior.filter((l) => l.key !== line.key));
                }}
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
        disabled={saving || maximum}
        onClick={() => add()}
      >
        Add other pay, equipment or a deduction
      </Btn>
      {maximum && <p className={cn(chromeText.sm, 'text-ink2')}>The limit is 50 manual lines.</p>}
      {removed && (
        <Btn
          type="button"
          variant="quiet"
          size="sm"
          disabled={saving || maximum}
          onClick={() => {
            setLines((prior) => prior.toSpliced(removed.index, 0, removed.line));
            setRemoved(null);
          }}
        >
          Undo removal
        </Btn>
      )}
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
