import { Field, TextInput } from '@linearbits/sdk/ui';
import { ErpGrid, ErpSection, ErpSwitch } from '@erp/components/PageKit';

export interface CommissionPayValues {
  readonly commission_with_payroll?: boolean;
  readonly commission_pay_name?: string;
  readonly commission_taxable?: boolean;
}

/** Whether payroll pays approved sales commission, and how the payslip shows it. */
export function CommissionPaySettings({
  value,
  disabled,
  onChange,
}: {
  readonly value: CommissionPayValues;
  readonly disabled: boolean;
  readonly onChange: <K extends keyof CommissionPayValues>(
    key: K,
    value: CommissionPayValues[K],
  ) => void;
}) {
  const withPayroll = value.commission_with_payroll ?? false;
  return (
    <ErpSection
      title="Sales commission"
      description="Approved commission is paid one way or the other, never both."
      padded
      stack
    >
      <ErpSwitch
        label="Pay commission with payroll"
        hint="On: each payroll run adds the commission approved for what was earned by the end of its period. Off: it is marked paid on the Commissions page."
        checked={withPayroll}
        disabled={disabled}
        onChange={(next) => onChange('commission_with_payroll', next)}
      />
      {withPayroll && (
        <>
          <ErpGrid min="12rem">
            <Field label="Name on the payslip" required>
              <TextInput
                required
                maxLength={120}
                disabled={disabled}
                value={value.commission_pay_name ?? 'Sales commission'}
                onChange={(e) => onChange('commission_pay_name', e.target.value)}
              />
            </Field>
          </ErpGrid>
          <ErpSwitch
            label="Commission counts for income tax"
            checked={value.commission_taxable ?? true}
            disabled={disabled}
            onChange={(next) => onChange('commission_taxable', next)}
          />
        </>
      )}
    </ErpSection>
  );
}
