import { useState } from 'react';
import { parseAmount } from '../lib/checkout';
import type { CartLine } from '../lib/cart';
import { pressPad, type PadKey } from '../lib/keypad';
import { measuredUnit, roundMeasure } from '../lib/measured';

interface Typing {
  readonly key: string;
  readonly text: string;
  /** The quantity the text stood for: any other on the line means it changed elsewhere. */
  readonly quantity: number;
}

/**
 * The number pad acting on the selected line's quantity. The first digit
 * replaces the quantity and the next ones follow it; the delete key takes
 * digits off down to 0, where another takes the line off. Only a quantity
 * above zero is ever put on the line, so a 0 still waits for its number. A weighed line is typed in
 * its small unit (grams for a product priced per kg).
 */
export function useLineKeypad({
  line,
  onQuantity,
  onRemove,
}: {
  readonly line: CartLine | null;
  readonly onQuantity: (key: string, quantity: number) => void;
  readonly onRemove: (key: string) => void;
}) {
  const [typing, setTyping] = useState<Typing | null>(null);
  const unit = measuredUnit(line?.unit);
  const per = unit?.small?.per ?? 1;
  const decimals = unit?.small ? 0 : 3;
  const editable = !!line && !line.giftCard && !line.appointmentId;
  const current =
    line && typing?.key === line.key && typing.quantity === line.quantity ? typing.text : null;

  const press = (key: PadKey) => {
    if (!line || !editable) return;
    const shown = String(roundMeasure(line.quantity * per));
    if (key === 'back' && current === '0') {
      setTyping(null);
      onRemove(line.key);
      return;
    }
    const text = pressPad(current ?? (key === 'back' ? shown : ''), key, decimals) || '0';
    const typed = parseAmount(text, decimals);
    const quantity = typed === null ? 0 : roundMeasure(typed / per);
    if (quantity > 0) onQuantity(line.key, quantity);
    setTyping({ key: line.key, text, quantity: quantity > 0 ? quantity : line.quantity });
  };

  return {
    press,
    editable,
    decimals: decimals > 0,
    /** A half-typed number the line cannot take yet ("0."), to show beside it. */
    pending: current !== null && !(Number(current) > 0) ? current : null,
    reset: () => setTyping(null),
  };
}
