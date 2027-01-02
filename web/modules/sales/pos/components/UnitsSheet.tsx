import { useState } from 'react';
import { Btn, chromeText, cn, Skeleton } from '@linearbits/sdk/ui';
import { NO_PICKS, type LinePicks } from '@erp/kit/trackingPicks';
import { ErpDialog } from '@erp/components/ErpDialog';
import { LoadFailed } from '@erp/components/HubParts';
import { TrackingPicker } from '@erp/components/SellableTracking';
import type { CartLine } from '../lib/cart';
import { errorText } from '../lib/errors';
import { lookupCode } from '../lib/posApi';
import { scanMatchOf, serialOutText } from '../lib/scanner';
import { useWedgeScanner } from '../lib/useTillDevice';
import type { useLineUnits } from './useLineUnits';

/**
 * Which units of a line leave the shop: a tick per serial number, or how much
 * of each batch. A scanned serial number ticks itself, so nothing is focused.
 */
export function UnitsSheet({
  line,
  units,
  onPicks,
  onClose,
}: {
  readonly line: CartLine;
  readonly units: ReturnType<typeof useLineUnits>;
  readonly onPicks: (key: string, picks: LinePicks) => void;
  readonly onClose: () => void;
}) {
  const [notice, setNotice] = useState<string | null>(null);
  const found = units.unitsOf(line.key);
  const serials = line.tracks === 'serial';
  const problem = units.problemOf(line);
  const picks = line.picks ?? NO_PICKS;
  const choose = (next: LinePicks) => {
    setNotice(null);
    onPicks(line.key, next);
  };
  const tick = (serial: string) => {
    const chosen = found?.chosen.serials ?? [];
    if (chosen.includes(serial)) return setNotice(`Serial number ${serial} is already chosen.`);
    choose({ serials: [...chosen, serial], batches: null });
  };
  const onScan = async (code: string) => {
    if (!serials || !found) return;
    if (found.options.serials?.includes(code)) return tick(code);
    try {
      const match = scanMatchOf(await lookupCode(code), code);
      if (match.kind === 'serial_out') return setNotice(serialOutText(match));
      if (match.kind !== 'product' || !match.serial)
        return setNotice(`${code} is not a serial number in stock.`);
      if (match.productId !== line.productId || (match.variantId ?? '') !== (line.variantId ?? ''))
        return setNotice(`Serial number ${match.serial} belongs to another product.`);
      tick(match.serial);
    } catch (err) {
      setNotice(errorText(err, 'The scan could not be looked up.'));
    }
  };
  useWedgeScanner((code) => void onScan(code), serials);
  return (
    <ErpDialog
      open
      size="medium"
      hue="emerald"
      onClose={onClose}
      title={serials ? `Serial numbers of ${line.name}` : `Batches of ${line.name}`}
      subtitle={
        serials
          ? 'Scan each unit, or tick its number.'
          : 'The earliest expiry goes first. Change it when you take another batch off the shelf.'
      }
      footer={
        <>
          <Btn variant="quiet" className="min-h-12" onClick={onClose}>
            {problem ? 'Later' : 'Close'}
          </Btn>
          <Btn
            variant="primary"
            className="min-h-12 flex-1 justify-center text-base"
            disabled={problem !== null}
            onClick={onClose}
          >
            Done
          </Btn>
        </>
      }
    >
      {units.error && !found ? (
        <LoadFailed
          title={serials ? 'Could not load the serial numbers.' : 'Could not load the batches.'}
          error={units.error}
          onRetry={units.reload}
        />
      ) : !found ? (
        units.loading ? (
          <Skeleton
            className="h-32 w-full"
            ariaLabel={serials ? 'Loading serial numbers' : 'Loading batches'}
          />
        ) : (
          <p className={cn(chromeText.sm, 'm-0 text-warn')}>
            {units.blocked ?? 'This register has no warehouse to sell from.'}
          </p>
        )
      ) : (
        <TrackingPicker
          name={line.name}
          options={found.options}
          quantity={line.quantity}
          picks={picks}
          chosen={found.chosen}
          error={found.error}
          line={{
            productId: line.productId,
            variantId: line.variantId ?? '',
            warehouseId: units.warehouseId,
          }}
          onChange={choose}
        />
      )}
      {notice && (
        <p role="status" className={cn(chromeText.sm, 'mt-2 mb-0 text-warn')}>
          {notice}
        </p>
      )}
    </ErpDialog>
  );
}
