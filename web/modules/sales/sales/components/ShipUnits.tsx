import { useState } from 'react';
import { Field, Skeleton } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import {
  NO_PICKS,
  picksError,
  picksPayload,
  resolvePicks,
  type LinePicks,
} from '@erp/kit/trackingPicks';
import { LoadFailed } from '@erp/components/HubParts';
import { TRACKING_UNKNOWN, useTracking } from '@erp/components/productTracking';
import { RefPicker } from '@erp/components/RefPicker';
import {
  sellableLineKey,
  TrackingPicker,
  useSellableTracking,
} from '@erp/components/SellableTracking';
import { SHIP_FROM_WAREHOUSE } from '../lib/actions';
import { shipLines, type ShipLine } from '../lib/shipLines';

/**
 * Whether the document ships goods tracked by serial number or batch, which
 * are chosen as an order is invoiced or a draft invoice is issued.
 */
export function useShipsTracked(document: ErpRecord | undefined): boolean {
  const goods = document ? shipLines(document) : [];
  const flags = useTracking(
    goods.map((line) => line.productId),
    goods.map((line) => line.variantId),
  );
  return goods.some((line) => {
    const tracking = flags.of?.(line.productId, line.variantId);
    return !!tracking && (tracking.serial || tracking.batch);
  });
}

export type ShipUnits = ReturnType<typeof useShipUnits>;

/**
 * The serial numbers and batches the lines ship from `warehouseId`: which
 * lines need them, what is chosen, what is missing, and each line's payload.
 */
export function useShipUnits(lines: readonly ShipLine[], warehouseId: string) {
  // By warehouse too: another warehouse has other units.
  const [picked, setPicked] = useState<Readonly<Record<string, LinePicks>>>({});
  const flags = useTracking(
    lines.map((line) => line.productId),
    lines.map((line) => line.variantId),
  );
  const tracked = lines.filter((line) => {
    const tracking = flags.of?.(line.productId, line.variantId);
    return !!tracking && (tracking.serial || tracking.batch);
  });
  const place = (line: ShipLine) => ({
    productId: line.productId,
    variantId: line.variantId,
    warehouseId: line.warehouseId || warehouseId,
  });
  const keyOf = (line: ShipLine) => `${line.index}|${sellableLineKey(place(line))}`;
  const sellable = useSellableTracking(tracked.map(place));
  const needsWarehouse = tracked.some((line) => line.quantity > 0 && !place(line).warehouseId);

  const units = new Map(
    tracked.map((line) => {
      const options = sellable.data?.get(sellableLineKey(place(line)));
      const picks = picked[keyOf(line)] ?? line.picks ?? NO_PICKS;
      const chosen = options && resolvePicks(options, picks, line.quantity, 'earliest');
      return [
        line.index,
        {
          line,
          place: place(line),
          options,
          picks,
          chosen,
          error: options && chosen ? picksError(options, chosen, line.quantity) : null,
          onChange: (next: LinePicks) =>
            setPicked((current) => ({ ...current, [keyOf(line)]: next })),
        },
      ] as const;
    }),
  );
  const shipping = [...units.values()].filter((unit) => unit.line.quantity > 0);
  const notReady = !flags.of
    ? TRACKING_UNKNOWN
    : shipping.some((unit) => unit.place.warehouseId && !unit.options)
      ? 'The serial numbers and batches of this warehouse have not loaded yet.'
      : null;
  return {
    units,
    /** Whether someone changed which units leave. */
    edited: Object.keys(picked).length > 0,
    tracked: tracked.length > 0,
    /** Whether any tracked line still has units to choose. */
    choosing: shipping.length > 0,
    needsWarehouse,
    failed: flags.failed,
    loadError: sellable.error,
    reload: sellable.reload,
    /** What is still loading or failed to, when that stops the document. */
    notReady,
    ready: !needsWarehouse && !notReady && !shipping.some((unit) => unit.error),
    payload: (index: number): Record<string, unknown> => {
      const unit = units.get(index);
      return unit?.chosen && unit.line.quantity > 0 ? picksPayload(unit.chosen) : {};
    },
  };
}

/** The warehouse the goods leave: its units are the ones offered. */
export function ShipWarehouse({
  value,
  missing,
  hint = 'The serial numbers and batches below are the ones it holds.',
  onChange,
  onAutoSelect,
}: {
  readonly value: string;
  /** Tracked goods ship and no warehouse was chosen. */
  readonly missing: boolean;
  readonly hint?: string | undefined;
  readonly onChange: (id: string) => void;
  /** The company's default warehouse filled itself in. */
  readonly onAutoSelect: (id: string) => void;
}) {
  return (
    <Field
      label={SHIP_FROM_WAREHOUSE.label}
      required
      hint={hint}
      error={missing ? 'Choose the warehouse the goods ship from.' : undefined}
    >
      <RefPicker
        entity="Warehouse"
        name="warehouse_id"
        label={SHIP_FROM_WAREHOUSE.label}
        filter={{ is_active: true }}
        value={value}
        onChange={onChange}
        allowCreate={false}
        autoSelect="default"
        onAutoSelect={onAutoSelect}
        placeholder={SHIP_FROM_WAREHOUSE.placeholder}
      />
    </Field>
  );
}

/** One line's units to choose; nothing for a line that is not tracked. */
export function ShipLineUnits({
  ship,
  index,
  attempted,
}: {
  readonly ship: ShipUnits;
  readonly index: number;
  readonly attempted: boolean;
}) {
  const unit = ship.units.get(index);
  if (!unit || !(unit.line.quantity > 0) || !unit.place.warehouseId) return null;
  if (ship.loadError && !unit.options) {
    return (
      <LoadFailed
        title={`Could not load the serial numbers and batches of ${unit.line.name}.`}
        error={ship.loadError}
        onRetry={ship.reload}
      />
    );
  }
  if (!unit.options || !unit.chosen) {
    return <Skeleton className="mt-2 h-8" ariaLabel={`Loading the stock of ${unit.line.name}`} />;
  }
  return (
    <TrackingPicker
      name={unit.line.name}
      options={unit.options}
      quantity={unit.line.quantity}
      picks={unit.picks}
      chosen={unit.chosen}
      error={attempted ? unit.error : null}
      line={unit.place}
      onChange={unit.onChange}
    />
  );
}
