import { useEffect, useState } from 'react';
import { useToast } from '@linearbits/sdk/ui';
import {
  duplicateCartLine,
  replaceCartLine,
  type CartDiscount,
  type CartLine,
  type TaxExemptOverride,
} from '../lib/cart';
import type { OnlineOrderRef, ParkedCart } from '../lib/parked';
import type { ExchangeCreditSelection } from './ReturnSheet';

/**
 * The order being rung up: its lines, whose it is, what comes off it, and the
 * line picked on it. `replace` swaps all of it at once, so nothing of the last
 * order rides along on the next.
 */
export function useOrderInHand() {
  const toast = useToast();
  const [lines, setLines] = useState<readonly CartLine[]>([]);
  /** Counts the orders, so late work can tell that its order is gone. */
  const [generation, setGeneration] = useState(0);
  const [discount, setDiscount] = useState<CartDiscount | null>(null);
  const [customerId, setCustomerId] = useState('');
  const [couponCode, setCouponCode] = useState('');
  const [salesRepId, setSalesRepId] = useState('');
  const [exchangeCredit, setExchangeCredit] = useState<ExchangeCreditSelection | null>(null);
  const [onlineOrder, setOnlineOrder] = useState<OnlineOrderRef | null>(null);
  const [orderNote, setOrderNote] = useState('');
  const [taxExemptOverride, setTaxExemptOverride] = useState<TaxExemptOverride | null>(null);
  const [selectedKey, setSelectedKey] = useState<string | null>(null);
  const empty = lines.length === 0;
  useEffect(() => {
    if (empty) {
      setOnlineOrder(null);
      setTaxExemptOverride(null);
      setOrderNote('');
    }
  }, [empty]);
  // Without a pick it is the last line rung up. Once the picked line is gone it is none, so
  // nothing typed next lands on another line.
  const selected =
    (selectedKey === null ? lines.at(-1) : lines.find((l) => l.key === selectedKey)) ?? null;

  return {
    lines,
    setLines,
    generation,
    discount,
    setDiscount,
    customerId,
    couponCode,
    setCouponCode,
    /** Who sold the order; empty is the cashier. */
    salesRepId,
    setSalesRepId,
    exchangeCredit,
    setExchangeCredit,
    /** The online order this sale pays for. */
    onlineOrder,
    /** Sells what is in the cart as an ordinary sale; the online order stays open. */
    releaseOnlineOrder: () => setOnlineOrder(null),
    orderNote,
    setOrderNote,
    taxExemptOverride,
    setTaxExemptOverride,
    selected,
    setSelectedKey,
    /** Puts a resumed cart in hand, or an empty order. */
    replace: (cart: ParkedCart | null) => {
      setGeneration((value) => value + 1);
      setLines(cart?.lines ?? []);
      setDiscount(cart?.discount ?? null);
      setCustomerId(cart?.customerId ?? '');
      setCouponCode(cart?.couponCode ?? '');
      setSalesRepId(cart?.salesRepId ?? '');
      setExchangeCredit(cart?.exchangeCredit ?? null);
      setOnlineOrder(cart?.onlineOrder ?? null);
      setOrderNote(cart?.note ?? '');
      setTaxExemptOverride(null);
      setSelectedKey(null);
    },
    duplicateLine: (key: string) => {
      setLines((current) => duplicateCartLine(current, key));
    },
    /** An edited line can merge into another; the pick follows it. */
    changeLine: (key: string, next: CartLine) => {
      setLines((current) => replaceCartLine(current, key, next));
      if (selectedKey === key) setSelectedKey(next.key);
    },
    // The server spends an exchange only for the customer the goods came back from.
    startExchange: (credit: ExchangeCreditSelection) => {
      setExchangeCredit(credit);
      setCustomerId(credit.customerId ?? '');
    },
    changeCustomer: (id: string) => {
      if (exchangeCredit && id !== (exchangeCredit.customerId ?? '')) {
        toast.push(
          exchangeCredit.customerId
            ? 'The exchange credit belongs to this customer. Take it off the order to change the customer.'
            : 'The exchange came from a sale without a customer. Take the credit off the order to add one.',
          'warn',
        );
        return;
      }
      setCustomerId(id);
    },
  };
}
