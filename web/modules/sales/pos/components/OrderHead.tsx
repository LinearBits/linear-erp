import type { useKitchenOrder } from './useKitchenOrder';
import type { useOrderInHand } from './useOrderInHand';
import { HospitalityBar } from './HospitalityBar';
import { OnlineOrderInHand } from './OnlineOrderNotes';

/** Above the cart of a till that serves tables: its table and kitchen, and the online order it pays for. */
export function OrderHead({
  kitchen,
  order,
  total,
  money,
  onPanel,
}: {
  readonly kitchen: ReturnType<typeof useKitchenOrder>;
  readonly order: ReturnType<typeof useOrderInHand>;
  /** What the sale comes to; undefined while it is worked out. */
  readonly total: number | undefined;
  readonly money: (n: number) => string;
  readonly onPanel: (panel: { readonly kind: 'table-floor' | 'split-check' }) => void;
}) {
  return (
    <div className="border-b border-edge p-2">
      <HospitalityBar
        kitchen={kitchen}
        hasLines={order.lines.length > 0}
        onPickTable={() => onPanel({ kind: 'table-floor' })}
        onSplitCheck={() => onPanel({ kind: 'split-check' })}
      />
      {order.onlineOrder && (
        <OnlineOrderInHand
          order={order.onlineOrder}
          total={total}
          money={money}
          onRelease={order.releaseOnlineOrder}
        />
      )}
    </div>
  );
}
