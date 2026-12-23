import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpBootstrap, useErpCan } from '@erp/hooks/useErpSession';
import { giftCardsOnSale } from '../lib/posApi';
import { fetchPosHospitalityEnabled } from '../lib/posHospitalityApi';
import { findTillOrders } from '../lib/tillOrders';
import { fetchSalespersonAsked } from '../lib/salespeople';
import { useOnline } from './GiftCardSale';

/** What this till does besides selling goods: its switches (Settings → POS) and the apps that are on. */
export function useTillFeatures(registerId = '') {
  const hospitality = useErpResource('pos:hospitality-enabled', fetchPosHospitalityEnabled);
  const sellsGiftCards = useErpResource('pos:gift-cards-on-sale', giftCardsOnSale);
  const asksSalesperson = useErpResource('pos:salesperson-asked', fetchSalespersonAsked);
  const bootstrap = useErpBootstrap();
  const online = useOnline();
  const can = useErpCan();
  const orders = useErpResource(
    registerId && online && can('payment:create') ? `pos:till-orders:find:${registerId}:` : null,
    (signal) => findTillOrders(registerId, '', signal),
  );
  // Gift cards need the Gift cards app on and the till's switch (Settings → POS).
  const giftCardsOn =
    sellsGiftCards.data !== false &&
    (!bootstrap.data || bootstrap.data.enabledModules.has('giftcards'));
  return {
    online,
    hospitalityMode: hospitality.data === true,
    asksSalesperson: asksSalesperson.data === true,
    giftCardsOn,
    /** Known to be on: the customer's screen offers a balance check only then. */
    giftCardsKnown: giftCardsOn && sellsGiftCards.data === true,
    tipsOn: bootstrap.data?.enabledModules.has('tips') === true,
    /** Setting goods aside for a customer who pays in parts (Settings → Sales & CRM). */
    layawayOn: online && orders.data?.layaway_on === true,
    // Charging a booking needs the Bookings app on and a connection to read them.
    bookingsOn: online && bootstrap.data?.enabledModules.has('bookings') === true,
  };
}
