import { Field, TextInput } from '@linearbits/sdk/ui';
import type { AdjustmentProblem } from './adjustStockValidation';

export function AdjustmentAmounts({
  serial,
  opening,
  invalid,
  quantity,
  unitCost,
  defaultCost,
  onChange,
}: {
  readonly serial: boolean;
  readonly opening: boolean;
  readonly invalid: AdjustmentProblem | null;
  readonly quantity: string;
  readonly unitCost: string;
  readonly defaultCost: number | null;
  readonly onChange: (field: 'quantity' | 'unitCost', value: string) => void;
}) {
  return (
    <div className="grid grid-cols-1 gap-x-5 gap-y-4 sm:grid-cols-2">
      {!serial && (
        <Field
          label="Quantity"
          required
          hint="Always positive: the reason says whether stock goes up or down."
          error={invalid?.field === 'quantity' ? invalid.message : undefined}
        >
          <TextInput
            type="number"
            min={0}
            step="0.0001"
            inputMode="decimal"
            required
            value={quantity}
            onChange={(e) => onChange('quantity', e.target.value)}
          />
        </Field>
      )}
      {opening && (
        <Field
          label="Opening unit cost"
          required={defaultCost === null}
          error={invalid?.field === 'unitCost' ? invalid.message : undefined}
          hint={
            defaultCost === null
              ? 'Enter the value per unit in company currency. Enter 0 for free stock.'
              : `Leave blank to use the current unit cost of ${defaultCost} in company currency.`
          }
        >
          <TextInput
            type="number"
            min={0}
            max="9999999999.9999"
            step="0.0001"
            inputMode="decimal"
            required={defaultCost === null}
            value={unitCost}
            placeholder={defaultCost === null ? '' : String(defaultCost)}
            onChange={(e) => onChange('unitCost', e.target.value)}
          />
        </Field>
      )}
    </div>
  );
}
