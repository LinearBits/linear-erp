import { Field, TextInput } from '@linearbits/sdk/ui';
import { ErpGrid } from '@erp/components/PageKit';
import { RefPicker } from '@erp/components/RefPicker';
import { useErpCan } from '@erp/hooks/useErpSession';

/** Who an expense was bought from, and the tax its receipt shows, as typed. */
export interface ExpenseSupplier {
  readonly id: string;
  readonly name: string;
  readonly tax: string;
}

export const NO_EXPENSE_SUPPLIER: ExpenseSupplier = { id: '', name: '', tax: '' };

/** Why the tax typed cannot be booked with `amount`, or null when it can. */
export function expenseTaxProblem(tax: string, amount: number): string | null {
  if (!tax.trim()) return null;
  const value = Number(tax);
  if (!Number.isFinite(value) || value < 0) return 'Enter the tax as an amount, or leave it empty.';
  return value > 0 && value >= amount ? 'The tax is part of the amount, so it must be less.' : null;
}

export function expenseSupplierDetails(supplier: ExpenseSupplier): Record<string, unknown> {
  const tax = Number(supplier.tax);
  return {
    supplier_id: supplier.id || undefined,
    supplier_name: supplier.id ? undefined : supplier.name.trim() || undefined,
    tax_amount: tax > 0 ? tax : undefined,
  };
}

/** A role that may see suppliers chooses one on file; any other types the name on the receipt. */
export function ExpenseSupplierFields({
  value,
  taxError,
  onChange,
}: {
  readonly value: ExpenseSupplier;
  readonly taxError: string | undefined;
  readonly onChange: (value: ExpenseSupplier) => void;
}) {
  const can = useErpCan();
  return (
    <ErpGrid min="9rem" fit>
      <Field label="Bought from">
        {can('vendor:view') ? (
          <RefPicker
            name="supplier_id"
            label="Bought from"
            entity="Vendor"
            value={value.id}
            placeholder="Supplier, if there is one"
            onChange={(id) => onChange({ ...value, id })}
          />
        ) : (
          <TextInput
            value={value.name}
            autoComplete="off"
            placeholder="Name on the receipt"
            onChange={(e) => onChange({ ...value, name: e.target.value })}
          />
        )}
      </Field>
      <Field
        label="Tax included"
        hint="The tax the receipt shows. It is claimed back instead of counted as cost."
        error={taxError}
      >
        <TextInput
          type="number"
          inputMode="decimal"
          min="0"
          step="0.01"
          value={value.tax}
          placeholder="0.00"
          onChange={(e) => onChange({ ...value, tax: e.target.value })}
        />
      </Field>
    </ErpGrid>
  );
}
