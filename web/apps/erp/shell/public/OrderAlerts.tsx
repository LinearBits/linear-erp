import { useEffect, useRef } from 'react';
import {
  alertInBackground,
  markTab,
  useBrowserAlerts,
  type BrowserAlerts,
} from '@erp/kit/browserAlerts';
import { BrowserAlertsToggle } from '@erp/components/BrowserAlertsToggle';
import type { OrderStatus, OrderVisit } from './orderApi';

const ALERTS = 'my-order';
/** What a guest who looked away wants to hear. */
const NEWS: ReadonlySet<OrderStatus> = new Set(['accepted', 'ready', 'declined', 'cancelled']);

/** The guest's choice to be notified about their orders in this browser. */
export const useOrderAlerts = () => useBrowserAlerts(ALERTS);

/**
 * Tells a guest who looked away that the order changed: the tab's title says
 * so, and the browser notifies them when they asked for that here. The page
 * has to stay open in a tab.
 */
export function OrderAlerts({
  alerts,
  visit,
  title,
  detail,
  over,
}: {
  readonly alerts: BrowserAlerts;
  readonly visit: OrderVisit;
  /** Where the order stands, as the page says it. */
  readonly title: string;
  readonly detail: string;
  readonly over: boolean;
}) {
  const told = useRef(visit.status);
  useEffect(() => {
    if (told.current === visit.status) return;
    told.current = visit.status;
    if (!NEWS.has(visit.status)) return;
    markTab(title);
    alertInBackground(ALERTS, `${visit.company.name}: ${title}`, {
      body: detail || `Order ${visit.number}`,
      tag: `order-${visit.number}-${visit.status}`,
    });
  }, [visit.status, visit.number, visit.company.name, title, detail]);
  if (over) return null;
  return (
    <BrowserAlertsToggle
      alerts={alerts}
      offLabel="Tell me when it’s ready"
      onText="This browser notifies you when your order changes, while this page stays open in a tab."
    />
  );
}
