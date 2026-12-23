import { createRuntimeToken } from '@/lib/runtime/appRuntimeTypes';
import { currentAppRuntime } from '@/lib/runtime/currentAppRuntime';
import type { ErpEntityAction } from '@erp/kit/entity';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';

/** One id per payslip until it is recorded, so a retry records the return once. */
const RETURN_IDS = createRuntimeToken<Map<string, string>>('erp/payslip-return-ids');
const returnIds = (): Map<string, string> => currentAppRuntime().get(RETURN_IDS, () => new Map());

function returnIdFor(payslipId: string): string {
  const id = returnIds().get(payslipId) ?? crypto.randomUUID();
  returnIds().set(payslipId, id);
  return id;
}

export const PAYSLIP_ACTIONS: readonly ErpEntityAction[] = [
  {
    id: 'payment-failed',
    label: 'Payment failed',
    from: ['paid'],
    permission: 'payroll_runs:edit',
    danger: true,
    confirm:
      'Use this when the bank sent the money back. The payment is taken out of the ledger, and the employee is owed again, so you can pay them another way from the run.',
    input: {
      key: 'return_date',
      label: 'Date the money came back',
      type: 'date',
      hint: 'Leave it blank for today.',
    },
    reason: { label: 'What went wrong', required: true },
    run: async (record, input) => {
      const payslipId = String(record.id ?? '');
      const date = typeof input.value === 'string' ? input.value.slice(0, 10) : '';
      const result = await callErpFunction('markPayslipPaymentFailed', {
        payslip_id: payslipId,
        return_id: returnIdFor(payslipId),
        reason: input.reason ?? '',
        ...(date ? { return_date: date } : {}),
      });
      returnIds().delete(payslipId);
      invalidateErpResources('entity:PayrollRun:');
      invalidateErpResources('entity:PayrollPayment:');
      invalidateErpResources('payroll:');
      return result;
    },
    done: 'Payment taken back. Pay the employee again from the run.',
  },
];
