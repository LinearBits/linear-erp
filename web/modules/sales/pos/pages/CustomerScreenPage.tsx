import { useEffect, useState } from 'react';
import { Maximize2Icon, Minimize2Icon, MonitorIcon, ShoppingBagIcon } from 'lucide-react';
import { Btn, chromeText, cn, EmptyState } from '@linearbits/sdk/ui';
import { ERP_PATHS } from '@erp/erpPaths';
import { ButtonLink } from '@erp/components/ButtonLink';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import { ShopperCart, ShopperWelcome } from '../components/ShopperScreen';
import { KioskFrame } from '../components/WholeWindow';
import { DISPLAY_STALE_MS, type DisplayOffer, type DisplayState } from '../lib/customerDisplay';
import { displayChannelsSupported, useDisplaySubscriber } from '../lib/useDisplayChannel';
import { useFullScreen } from '../lib/useFullScreen';

const NO_OFFERS: readonly DisplayOffer[] = [];

/**
 * `/erp/pos/customer-screen?register=…`: what the shopper reads. It follows the
 * till ringing up on that register in this browser over a `BroadcastChannel`
 * and asks the server for nothing, so it needs no account: a paired terminal
 * has none to give it.
 */
export default function CustomerScreenPage() {
  const [registerId] = useQueryParam('register', '');
  return <RegisterDisplay key={registerId} registerId={registerId} />;
}

function RegisterDisplay({ registerId }: { readonly registerId: string }) {
  const [reconnect, setReconnect] = useState(0);
  const states = useDisplaySubscriber(registerId ? [registerId] : [], reconnect);
  const latest = registerId ? states[registerId] : undefined;
  const [stale, setStale] = useState<DisplayState | undefined>();
  const state = stale === latest ? undefined : latest;
  useEffect(() => {
    if (!latest || latest.phase === 'idle') return;
    const timer = window.setTimeout(() => setStale(latest), DISPLAY_STALE_MS);
    return () => window.clearTimeout(timer);
  }, [latest]);
  const full = useFullScreen();
  // The welcome keeps the shop's name between two shifts, when no till is open.
  const [shop, setShop] = useState<{
    readonly name: string;
    readonly offers: readonly DisplayOffer[];
  }>({ name: '', offers: NO_OFFERS });
  useEffect(() => {
    if (state) setShop({ name: state.shopName, offers: state.offers });
  }, [state]);

  const live =
    state && (state.phase === 'paid' || (state.phase !== 'idle' && state.lines.length > 0));
  const problem = !displayChannelsSupported()
    ? 'This browser cannot follow the till. Use a current Chrome, Edge, Firefox, or Safari.'
    : !registerId
      ? 'Open this screen from the till: Till, then Customer display.'
      : null;

  return (
    <KioskFrame
      title={shop.name || 'Customer display'}
      audience="shopper"
      bar={
        <>
          <ShoppingBagIcon aria-hidden="true" className="size-5 text-[var(--eh-ink)]" />
          <span className="min-w-0 flex-1 truncate text-base font-semibold text-ink">
            {live ? shop.name || state.registerName || 'Checkout' : ''}
          </span>
          {state?.cashierName && (
            <span className={cn(chromeText.sm, 'text-ink3')}>Served by {state.cashierName}</span>
          )}
          {!state && !problem && (
            <>
              <span role="status" className={cn(chromeText.sm, 'text-ink3')}>
                Waiting for the till
              </span>
              <Btn size="sm" variant="quiet" onClick={() => setReconnect((count) => count + 1)}>
                Reconnect
              </Btn>
            </>
          )}
          {full.supported && (
            <Btn
              variant="quiet"
              className="min-h-10 pointer-coarse:min-h-11"
              icon={
                full.active ? (
                  <Minimize2Icon className="size-4" />
                ) : (
                  <Maximize2Icon className="size-4" />
                )
              }
              onClick={full.toggle}
            >
              <span className="sr-only">
                {full.active ? 'Leave full screen' : 'Full screen'}
              </span>
            </Btn>
          )}
        </>
      }
    >
      <PanelBoundary what="the cart" resetKeys={[registerId, state?.phase]} bare>
        {problem ? (
          <div className="m-auto w-full max-w-md p-6" role="alert">
            <EmptyState
              titleAs="h1"
              icon={<MonitorIcon />}
              title={registerId ? 'Display unavailable' : 'Customer display'}
              hint={problem}
              action={
                <div className="flex flex-wrap items-center justify-center gap-2">
                  <ButtonLink to={ERP_PATHS.posTerminal} variant="primary">
                    Open Till
                  </ButtonLink>
                  <ButtonLink to={ERP_PATHS.workspace} variant="quiet">
                    Back to Home
                  </ButtonLink>
                </div>
              }
            />
          </div>
        ) : live ? (
          <ShopperCart state={state} />
        ) : (
          <ShopperWelcome shop={shop.name} offers={shop.offers} />
        )}
      </PanelBoundary>
    </KioskFrame>
  );
}
