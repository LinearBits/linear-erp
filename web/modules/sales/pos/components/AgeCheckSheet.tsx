import { IdCardIcon } from 'lucide-react';
import { Btn, chromeText, cn } from '@linearbits/sdk/ui';
import { formatDate, formatList } from '@erp/kit/format';
import { useErpCompany } from '@erp/hooks/useErpSession';
import { ErpDialog } from '@erp/components/ErpDialog';
import { latestBirthDate } from '../lib/ageCheck';
import { businessDay } from '../lib/endOfDay';
import type { useAgeCheck } from './useAgeCheck';

/**
 * Asks the cashier to look at the buyer's ID. The birth date itself is never typed or
 * kept. Nothing is focused: a scan ends in Enter, which must not confirm it.
 */
export function AgeCheckSheet({
  minAge,
  items,
  onConfirm,
  onClose,
}: {
  readonly minAge: number;
  readonly items: readonly string[];
  readonly onConfirm: () => void;
  readonly onClose: () => void;
}) {
  const zone = useErpCompany()?.timezone;
  const born = formatDate(latestBirthDate(minAge, businessDay(new Date(), zone)));
  return (
    <ErpDialog
      open
      size="small"
      hue="emerald"
      onClose={onClose}
      title={`Is the buyer ${minAge} or older?`}
      subtitle={formatList([...new Set(items)])}
      footer={
        <>
          <Btn variant="quiet" className="min-h-12" onClick={onClose}>
            Not checked
          </Btn>
          <Btn
            variant="primary"
            className="min-h-12 flex-1 justify-center text-base"
            onClick={onConfirm}
          >
            {`I checked: ${minAge} or older`}
          </Btn>
        </>
      }
    >
      <div className="flex flex-col items-center gap-3 py-4 text-center">
        <IdCardIcon aria-hidden="true" className="size-8 text-[var(--eh-ink)]" />
        <p className={cn(chromeText.sm, 'm-0 text-ink2')}>
          Look at the buyer’s ID. The birth date must be
        </p>
        <p className="m-0 text-2xl font-semibold text-ink">{`${born} or earlier`}</p>
        <p className={cn(chromeText.xs, 'm-0 max-w-prose text-ink3')}>
          The sale keeps that you checked, not the birth date. Without a check, take these items off
          the order before payment.
        </p>
      </div>
    </ErpDialog>
  );
}

/** The check the sale in hand waits for. */
export function SaleAgeCheck({
  age,
  onConfirmed,
}: {
  readonly age: ReturnType<typeof useAgeCheck>;
  readonly onConfirmed: () => void;
}) {
  return (
    <AgeCheckSheet
      minAge={age.minAge}
      items={age.items}
      onConfirm={() => {
        age.confirm();
        onConfirmed();
      }}
      onClose={age.putOffCheck}
    />
  );
}
