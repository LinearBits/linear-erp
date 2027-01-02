import { ErpApiError } from '@erp-platform/api/http';
import { useMemo, useRef, useState } from 'react';
import { useToast } from '@linearbits/sdk/ui';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import type { CartDiscount, CartLine } from './cart';
import { newIdempotencyKey } from './checkout';
import { captureOfflineQueueScope, isLikelyOfflineError, scopeIsCurrent } from './offlineQueue';
import {
  parkedServerId,
  withServerParked,
  type OnlineOrderRef,
  type ParkedCart,
  type ParkedExchangeCredit,
  type ParkedTable,
} from './parked';
import { ensureServerParked, serverParkPayload, verifiedParkedRow } from './parkedServer';
import {
  createServerParkedOrder,
  deleteServerParkedOrder,
  listServerParkedOrders,
  markServerParkedOrderRecalled,
} from './posRegisterApi';
import type { OrderType } from './tableService';
import { useParkedCarts } from './useTillDevice';

interface SaleInHand {
  readonly lines: readonly CartLine[];
  readonly discount: CartDiscount | null;
  readonly customerId: string;
  readonly customerName: string;
  readonly total: number;
  readonly couponCode?: string | undefined;
  readonly note?: string | undefined;
  readonly exchangeCredit?: ParkedExchangeCredit | null | undefined;
  readonly table?: ParkedTable | null | undefined;
  readonly ticketIds?: readonly string[] | undefined;
  readonly orderType?: OrderType | undefined;
  readonly salesRepId?: string | undefined;
  readonly onlineOrder?: OnlineOrderRef | null | undefined;
}

export function useSaleParking({
  registerId,
  sessionId,
  sale,
  onRestore,
  onClear,
  kitchenBusy = false,
}: {
  readonly registerId: string;
  readonly sessionId: string;
  readonly sale: SaleInHand;
  readonly onRestore: (cart: ParkedCart) => void;
  readonly onClear: () => void;
  /**
   * A ticket of the sale in hand is on its way to the kitchen. Parked now, its lines would be
   * saved as unfired and fire a second time on resume, so the sale stays in hand until it is back.
   */
  readonly kitchenBusy?: boolean | undefined;
}) {
  const toast = useToast();
  const parked = useParkedCarts(registerId);
  const [busy, setBusy] = useState(false);
  const busyRef = useRef(false);
  const activeRegister = useRef(registerId);
  activeRegister.current = registerId;
  const serverParked = useErpResource(
    registerId ? `entity:ParkedOrder:pos:${registerId}` : null,
    (signal) => listServerParkedOrders(registerId, signal),
  );
  const carts = useMemo(
    () => withServerParked(parked.carts, serverParked.data ?? [], registerId),
    [parked.carts, serverParked.data, registerId],
  );
  const inHand = (): ParkedCart => ({
    id: newIdempotencyKey('cart'),
    registerId,
    label: '',
    parkedAt: new Date().toISOString(),
    customerId: sale.customerId,
    customerName: sale.customerName,
    lines: sale.lines,
    discount: sale.discount,
    ...(sale.couponCode?.trim() ? { couponCode: sale.couponCode.trim() } : {}),
    ...(sale.note?.trim() ? { note: sale.note.trim() } : {}),
    ...(sale.exchangeCredit ? { exchangeCredit: sale.exchangeCredit } : {}),
    ...(sale.table ? { table: sale.table } : {}),
    ...(sale.ticketIds && sale.ticketIds.length > 0 ? { ticketIds: sale.ticketIds } : {}),
    ...(sale.orderType ? { orderType: sale.orderType } : {}),
    ...(sale.salesRepId ? { salesRepId: sale.salesRepId } : {}),
    ...(sale.onlineOrder ? { onlineOrder: sale.onlineOrder } : {}),
  });
  const working = (value: boolean) => {
    busyRef.current = value;
    setBusy(value);
  };
  const report = (err: unknown) =>
    toast.push(
      err instanceof Error
        ? err.message
        : 'The parked cart could not be verified. Your saved carts are kept.',
      'warn',
    );
  const operationScope = () => {
    const scope = captureOfflineQueueScope();
    return () => activeRegister.current === registerId && scopeIsCurrent(scope);
  };

  const confirmPark = async (cart: ParkedCart, current: () => boolean) => {
    working(true);
    try {
      const row = await createServerParkedOrder(serverParkPayload(cart));
      if (!current()) return;
      const confirmed = verifiedParkedRow(row, cart).cart;
      parked.park(confirmed);
      invalidateErpResources('entity:ParkedOrder:');
      toast.push('Cart parked on this register', 'success');
    } catch (err) {
      if (!current()) return;
      if (
        err instanceof ErpApiError &&
        ((err.status === 400 && err.code === 'bad_request') ||
          (err.status === 403 && err.code === 'forbidden') ||
          (err.status === 422 && err.code === 'validation_error'))
      ) {
        const { server: _server, ...localCart } = cart;
        if (parked.park(localCart)) {
          toast.push(`${err.message} The cart remains available in this browser.`, 'warn');
          return;
        }
      }
      report(
        err instanceof Error
          ? new Error(
              `${err.message} The cart remains saved; reconnect to verify it before recall.`,
            )
          : err,
      );
    } finally {
      working(false);
    }
  };

  const waitForKitchen = () => {
    if (kitchenBusy)
      toast.push('Sending to the kitchen. Try again once the ticket is sent.', 'info');
    return kitchenBusy;
  };

  const park = async () => {
    if (busyRef.current || !registerId || sale.lines.length === 0 || waitForKitchen()) return;
    const remote = !!sessionId && (typeof navigator === 'undefined' || navigator.onLine);
    let current: (() => boolean) | undefined;
    if (remote) {
      try {
        current = operationScope();
      } catch (err) {
        report(err);
        return;
      }
    }
    const cart: ParkedCart = {
      ...inHand(),
      ...(remote ? { server: { state: 'pending' as const, sessionId, total: sale.total } } : {}),
    };
    if (!parked.park(cart)) {
      toast.push(
        'Could not park this sale. Resume a parked cart or free browser storage, then retry.',
        'warn',
      );
      return;
    }
    onClear();
    if (current) {
      await confirmPark(cart, current);
      return;
    }
    toast.push('Cart parked on this register', 'success');
  };

  const resumeRemote = async (selected: ParkedCart) => {
    let current: () => boolean;
    try {
      current = operationScope();
    } catch (err) {
      report(err);
      return;
    }
    working(true);
    try {
      if (!parked.park(selected))
        throw new Error(
          'Could not preserve the server cart locally. Free browser storage or a parked-cart slot and retry.',
        );
      const confirmed = await ensureServerParked(selected);
      if (!current()) return;
      if (!parked.park(confirmed.cart))
        throw new Error('Could not preserve the verified cart. Your current sale is kept.');
      const replacement = sale.lines.length > 0 ? inHand() : null;
      if (replacement) {
        if (!parked.park(replacement))
          throw new Error(
            'Could not keep the current sale. Resume a parked cart or free browser storage, then retry.',
          );
        onClear();
      }
      const id = parkedServerId(selected)!;
      const result = await markServerParkedOrderRecalled(id, registerId, confirmed.updatedAt);
      if (!current()) return;
      if (result['id'] !== id || result['status'] !== 'retrieved')
        throw new Error(
          'The server did not confirm recall. Saved carts are kept; verify the server result before retrying.',
        );
      parked.take(selected.id);
      onRestore(confirmed.cart);
      invalidateErpResources('entity:ParkedOrder:');
      toast.push(
        replacement ? 'Swapped carts: the one you had is parked' : 'Server cart recalled',
        'success',
      );
    } catch (err) {
      if (!current()) return;
      if (selected.server?.state === 'pending' && isLikelyOfflineError(err)) {
        const replacement = sale.lines.length > 0 ? inHand() : null;
        const { server: _server, ...localCart } = selected;
        if (replacement && !parked.park(replacement)) {
          report(
            new Error(
              'Could not keep the current sale. Free browser storage or a parked-cart slot and retry.',
            ),
          );
          return;
        }
        parked.take(selected.id);
        onRestore(localCart);
        toast.push('Offline: resumed locally saved cart. Verify orders once reconnected.', 'warn');
        return;
      }
      report(err);
    } finally {
      working(false);
    }
  };

  const resume = async (id: string) => {
    if (busyRef.current || waitForKitchen()) return;
    const selected = carts.find((cart) => cart.id === id);
    if (!selected) return;
    if (parkedServerId(selected)) {
      await resumeRemote(selected);
      return;
    }
    const replacement = sale.lines.length > 0 ? inHand() : null;
    const cart = parked.take(id, replacement);
    if (!cart) {
      toast.push('Could not resume the parked cart. Keep the current sale open and retry.', 'warn');
      return;
    }
    onRestore(cart);
    toast.push(
      replacement ? 'Swapped carts: the one you had is parked' : 'Cart resumed',
      'success',
    );
  };

  /** Puts a cart that was not parked here in hand; the sale in hand is parked. False when it cannot be. */
  const bring = (cart: ParkedCart): boolean => {
    if (busyRef.current || waitForKitchen()) return false;
    const replacement = sale.lines.length > 0 ? inHand() : null;
    if (replacement && !parked.park(replacement)) {
      toast.push(
        'Could not keep the current sale. Resume a parked cart or free browser storage, then retry.',
        'warn',
      );
      return false;
    }
    onRestore(cart);
    if (replacement) toast.push('The sale you had is parked', 'success');
    return true;
  };

  const dropRemote = async (selected: ParkedCart) => {
    let current: () => boolean;
    try {
      current = operationScope();
    } catch (err) {
      report(err);
      return;
    }
    working(true);
    try {
      const confirmed = await ensureServerParked(selected, true);
      if (!current()) return;
      if (confirmed.status === 'parked')
        await deleteServerParkedOrder(parkedServerId(selected)!, confirmed.updatedAt);
      if (!current()) return;
      parked.drop(selected.id);
      invalidateErpResources('entity:ParkedOrder:');
      toast.push('Parked order discarded', 'info');
    } catch (err) {
      if (!current()) return;
      if (selected.server?.state === 'pending' && isLikelyOfflineError(err)) {
        parked.drop(selected.id);
        toast.push('Offline: discarded locally pending parked cart.', 'info');
        return;
      }
      report(err);
    } finally {
      working(false);
    }
  };

  const drop = async (id: string) => {
    if (busyRef.current) return;
    const selected = carts.find((cart) => cart.id === id);
    if (!selected) return;
    if (parkedServerId(selected)) {
      await dropRemote(selected);
      return;
    }
    if (!parked.drop(id))
      report(new Error('Could not update the saved carts. The cart remains saved.'));
  };

  return {
    carts,
    park,
    resume,
    bring,
    drop,
    busy,
    serverParkedError: serverParked.error ?? null,
    reloadServerParked: serverParked.reload,
  };
}
