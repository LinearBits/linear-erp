import type { DialogStepTabItem } from '@linearbits/sdk/ui';

export type PaymentSheetMode = 'record' | 'deposit' | 'allocate' | 'credit-note';

export function buildPaymentModeTabs<
  M extends { readonly value: PaymentSheetMode; readonly label: string },
>(
  modes: readonly M[],
  activeMode: PaymentSheetMode,
  options: {
    readonly hasDeposits: boolean;
    readonly canAllocate: boolean;
    readonly canApplyCredit: boolean;
  },
): readonly DialogStepTabItem<PaymentSheetMode>[] {
  const allowed = modes.filter((m) =>
    m.value === 'deposit'
      ? options.hasDeposits
      : m.value === 'allocate'
        ? options.canAllocate
        : m.value === 'credit-note'
          ? options.canApplyCredit
          : true,
  );
  return allowed.map((m) => ({
    id: m.value,
    label: m.label,
    description:
      m.value === 'record'
        ? 'Receipt or payout'
        : m.value === 'deposit'
          ? 'Order deposit'
          : m.value === 'allocate'
            ? 'Unapplied payment'
            : 'Apply credit',
    status: activeMode === m.value ? ('pending' as const) : ('optional' as const),
  }));
}
