import {
  Field,
  INPUT_CLS,
  PillChoiceGroup,
  QuickFillChips,
  SyntaxClauseChip,
  TextArea,
  TextInput,
  type DialogStepTabItem,
} from '@linearbits/sdk/ui';
import { localIsoDay } from '@erp/kit/days';
import { ATTACHMENT_ACCEPT } from '@erp-platform/api/attachments';
import { ErpApiError } from '@erp-platform/api/http';
import { ruleBehind } from '@erp-platform/api/ruleRefusal';
import { formatList } from '@erp/kit/format';
import { CostCenterSelect } from './CostCenterSelect';
import type { CostCenterRef } from '../lib/costCenterOptions';

export type DirectExpenseTabId = 'expense' | 'vendor' | 'accounting';

/** Whether the company's budget rule held the payout back. */
export function heldByBudgetRule(err: unknown): boolean {
  return err instanceof ErpApiError && ruleBehind(err.details)?.key === 'budgeting.overage_policy';
}

/** A fresh idempotency key: `crypto.randomUUID` exists only in secure contexts. */
export function newExpenseIdempotencyKey(): string {
  return typeof crypto !== 'undefined' && 'randomUUID' in crypto
    ? crypto.randomUUID()
    : `expense-${Date.now()}-${Math.random().toString(36).slice(2)}`;
}

export function buildDirectExpenseTabs(state: {
  readonly expenseHasErr: boolean;
  readonly expenseReady: boolean;
  readonly vendorHasErr: boolean;
  readonly vendorSet: boolean;
  readonly supplierName: string;
  readonly receiptsCount: number;
  readonly accountingCount: number;
}): readonly DialogStepTabItem<DirectExpenseTabId>[] {
  return [
    {
      id: 'expense',
      label: 'Expense',
      description: state.expenseHasErr ? '1 error' : state.expenseReady ? 'Ready' : 'Required',
      status: state.expenseHasErr ? 'error' : state.expenseReady ? 'complete' : 'pending',
    },
    {
      id: 'vendor',
      label: 'Vendor & Tax',
      description: state.vendorHasErr
        ? '1 error'
        : state.vendorSet
          ? state.supplierName.trim() || 'Set'
          : 'Optional',
      status: state.vendorHasErr ? 'error' : state.vendorSet ? 'complete' : 'optional',
    },
    {
      id: 'accounting',
      label: 'Accounting & Files',
      description:
        state.receiptsCount > 0
          ? `${state.receiptsCount} ${state.receiptsCount === 1 ? 'file' : 'files'}`
          : state.accountingCount > 0
            ? `${state.accountingCount} set`
            : 'Optional',
      status: state.accountingCount > 0 ? 'complete' : 'optional',
    },
  ];
}

export function DirectExpensePaidDetails({
  method,
  date,
  onChangeMethod,
  onChangeDate,
}: {
  readonly method: string;
  readonly date: string;
  readonly onChangeMethod: (value: string) => void;
  readonly onChangeDate: (value: string) => void;
}) {
  return (
    <div className="flex flex-col gap-3">
      <div className="space-y-1.5">
        <div className="flex items-center gap-1.5">
          <span className="text-[12px] font-semibold uppercase tracking-wide text-ink3">
            Payment method
          </span>
          <SyntaxClauseChip>from</SyntaxClauseChip>
        </div>
        <PillChoiceGroup
          aria-label="Payment method"
          value={method}
          onChange={onChangeMethod}
          options={[
            { value: 'cash', label: 'Cash on hand' },
            { value: 'card', label: 'Card' },
            { value: 'bank_transfer', label: 'Bank transfer' },
          ]}
        />
      </div>
      <Field
        label="Expense date"
        quickFill={
          <QuickFillChips
            label="Quick expense date"
            activeValue={date}
            onPick={onChangeDate}
            options={[
              { label: 'Today', value: localIsoDay() },
              {
                label: 'Yesterday',
                value: (() => {
                  const d = new Date();
                  d.setDate(d.getDate() - 1);
                  return localIsoDay(d);
                })(),
              },
            ]}
          />
        }
      >
        <TextInput type="date" value={date} onChange={(e) => onChangeDate(e.target.value)} />
      </Field>
    </div>
  );
}

export function DirectExpenseAccountingTab({
  showCostCenter,
  centers,
  costCenterId,
  reference,
  receipts,
  notes,
  onChangeCostCenter,
  onChangeReference,
  onChangeReceipts,
  onChangeNotes,
}: {
  readonly showCostCenter: boolean;
  readonly centers: readonly CostCenterRef[];
  readonly costCenterId: string;
  readonly reference: string;
  readonly receipts: readonly File[];
  readonly notes: string;
  readonly onChangeCostCenter: (value: string) => void;
  readonly onChangeReference: (value: string) => void;
  readonly onChangeReceipts: (files: readonly File[]) => void;
  readonly onChangeNotes: (value: string) => void;
}) {
  return (
    <>
      {showCostCenter && centers.length > 0 && (
        <Field label="Cost center">
          <CostCenterSelect centers={centers} value={costCenterId} onChange={onChangeCostCenter} />
        </Field>
      )}
      <Field label="Reference number">
        <TextInput
          value={reference}
          autoComplete="off"
          onChange={(e) => onChangeReference(e.target.value)}
          placeholder="Receipt or voucher number"
        />
      </Field>
      <Field
        label="Receipt"
        hint={
          receipts.length > 0
            ? formatList(receipts.map((file) => file.name))
            : 'A picture or a PDF. It is kept with the expense, for people who may open it.'
        }
      >
        <input
          type="file"
          multiple
          accept={ATTACHMENT_ACCEPT}
          className={INPUT_CLS}
          onChange={(e) => onChangeReceipts([...(e.target.files ?? [])])}
        />
      </Field>
      <Field label="Notes">
        <TextArea
          placeholder="Paid on the company card."
          rows={2}
          value={notes}
          onChange={(e) => onChangeNotes(e.target.value)}
        />
      </Field>
    </>
  );
}
